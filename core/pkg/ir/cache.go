package ir

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// ReadArtifact loads a SPEC-110 EngineeringArtifact from a JSON file on disk.
func ReadArtifact(path string) (*EngineeringArtifact, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var art EngineeringArtifact
	if err := json.Unmarshal(data, &art); err != nil {
		return nil, fmt.Errorf("failed to parse artifact %s: %w", path, err)
	}
	return &art, nil
}

// ArtifactCache provides deterministic disk-backed caching keyed by source artifact ID & SHA-256 hash (SPEC-110).
type ArtifactCache struct {
	dir string
}

// NewArtifactCache creates a cache rooted at dir (e.g. _fenix/artifacts).
func NewArtifactCache(dir string) *ArtifactCache {
	return &ArtifactCache{dir: dir}
}

// LookupArchitecture returns a cached ArchitectureIR artifact if it exists on disk,
// depends on sourceArtifactID, matches sourceIRHash, and was produced by providerName.
func (c *ArtifactCache) LookupArchitecture(filename, sourceArtifactID, sourceIRHash, providerName string) (*EngineeringArtifact, string, bool) {
	if c == nil || c.dir == "" {
		return nil, "", false
	}

	path := filepath.Join(c.dir, filename)
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, "", false
	}

	var art EngineeringArtifact
	if err := json.Unmarshal(raw, &art); err != nil {
		return nil, "", false
	}

	// Verify dependency link
	dependsMatch := false
	for _, dep := range art.Relations.DependsOn {
		if dep == sourceArtifactID {
			dependsMatch = true
			break
		}
	}
	if !dependsMatch {
		return nil, "", false
	}

	// Inspect payload fields for source_ir_hash, provider, and blueprint_markdown
	payloadMap, ok := art.Payload.(map[string]any)
	if !ok {
		return nil, "", false
	}
	cachedHash, _ := payloadMap["source_ir_hash"].(string)
	cachedProvider, _ := payloadMap["provider"].(string)
	markdown, _ := payloadMap["blueprint_markdown"].(string)

	if cachedHash != sourceIRHash {
		return nil, "", false
	}
	if providerName != "" && cachedProvider != providerName {
		return nil, "", false
	}

	return &art, markdown, true
}
