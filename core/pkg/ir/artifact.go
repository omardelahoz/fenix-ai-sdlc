package ir

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// ArtifactStatus represents the lifecycle status of an EngineeringArtifact (SPEC-110).
type ArtifactStatus string

const (
	StatusDraft         ArtifactStatus = "DRAFT"
	StatusPendingReview ArtifactStatus = "PENDING_REVIEW"
	StatusApproved      ArtifactStatus = "APPROVED"
	StatusDeprecated    ArtifactStatus = "DEPRECATED"
)

// ArtifactMetadata contains provenance, status, and deterministic content hash.
type ArtifactMetadata struct {
	CreatedAt time.Time      `json:"created_at"`
	CreatedBy string         `json:"created_by"`
	Status    ArtifactStatus `json:"status"`
	Hash      string         `json:"hash"`
}

// ArtifactRelations captures the DAG linkages between artifacts (SPEC-110).
type ArtifactRelations struct {
	DependsOn  []string `json:"depends_on"`
	Implements []string `json:"implements"`
	Tests      []string `json:"tests"`
}

// EngineeringArtifact is the canonical ABI envelope for every IR persisted by Fénix (SPEC-110).
type EngineeringArtifact struct {
	ID            string            `json:"id"`
	Type          string            `json:"type"`
	Version       string            `json:"version"`
	SchemaVersion string            `json:"schema_version"`
	Metadata      ArtifactMetadata  `json:"metadata"`
	Relations     ArtifactRelations `json:"relations"`
	Payload       any               `json:"payload"`
}

// NewArtifact wraps a strongly-typed payload into a SPEC-110 EngineeringArtifact
// with deterministic SHA-256 hashing over payload + depends_on relations.
func NewArtifact(artType, version, createdBy string, relations ArtifactRelations, payload any) (*EngineeringArtifact, error) {
	if relations.DependsOn == nil {
		relations.DependsOn = []string{}
	}
	if relations.Implements == nil {
		relations.Implements = []string{}
	}
	if relations.Tests == nil {
		relations.Tests = []string{}
	}

	hash, err := computeArtifactHash(payload, relations.DependsOn)
	if err != nil {
		return nil, fmt.Errorf("failed to compute artifact hash: %w", err)
	}

	shortHash := hash[len("sha256:"):]
	if len(shortHash) > 12 {
		shortHash = shortHash[:12]
	}

	return &EngineeringArtifact{
		ID:            fmt.Sprintf("art_%s", shortHash),
		Type:          artType,
		Version:       version,
		SchemaVersion: "1.0",
		Metadata: ArtifactMetadata{
			CreatedAt: time.Now().UTC(),
			CreatedBy: createdBy,
			Status:    StatusDraft,
			Hash:      hash,
		},
		Relations: relations,
		Payload:   payload,
	}, nil
}

// computeArtifactHash computes SHA256(Serialize(Payload) + Serialize(DependsOn)) per SPEC-110.
func computeArtifactHash(payload any, dependsOn []string) (string, error) {
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	depBytes, err := json.Marshal(dependsOn)
	if err != nil {
		return "", err
	}

	h := sha256.New()
	h.Write(payloadBytes)
	h.Write([]byte("|"))
	h.Write(depBytes)
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}

// WriteArtifact serializes an EngineeringArtifact as formatted JSON into dir/filename.
func WriteArtifact(dir, filename string, art *EngineeringArtifact) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("failed to create artifact directory %s: %w", dir, err)
	}

	data, err := json.MarshalIndent(art, "", "  ")
	if err != nil {
		return "", fmt.Errorf("failed to marshal artifact: %w", err)
	}

	outPath := filepath.Join(dir, filename)
	if err := os.WriteFile(outPath, append(data, '\n'), 0o644); err != nil {
		return "", fmt.Errorf("failed to write artifact %s: %w", outPath, err)
	}

	return outPath, nil
}
