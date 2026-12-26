package ir

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/omardelahoz/fenix-ai-sdlc/core/internal/parser/grammar"
)

// RelationType defines typed edges in the Engineering IR dependency graph (SPEC-102).
type RelationType string

const (
	RelationContains   RelationType = "CONTAINS"
	RelationImplements RelationType = "IMPLEMENTS"
	RelationTests      RelationType = "TESTS"
	RelationDependsOn  RelationType = "DEPENDS_ON"
)

// DependencyEdge connects two strongly-typed IR nodes.
type DependencyEdge struct {
	SourceID string       `json:"source_id"`
	TargetID string       `json:"target_id"`
	Relation RelationType `json:"relation"`
}

// UserIR represents a normalized product user/actor.
type UserIR struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Descriptions []string `json:"descriptions,omitempty"`
}

// ConstraintIR represents a normalized system constraint (SLA, security, compliance).
type ConstraintIR struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Value        string   `json:"value,omitempty"`
	Descriptions []string `json:"descriptions,omitempty"`
}

// RequirementIR represents a normalized functional requirement.
type RequirementIR struct {
	ID          string `json:"id"`
	StoryID     string `json:"story_id"`
	Description string `json:"description"`
}

// ArchComponentIR represents a normalized architecture node in a story.
type ArchComponentIR struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Children []ArchComponentIR `json:"children,omitempty"`
}

// TestIR represents a normalized verification requirement.
type TestIR struct {
	ID          string `json:"id"`
	Kind        string `json:"kind,omitempty"`
	Description string `json:"description"`
}

// StoryIR represents a normalized user story with requirements, acceptance, architecture, and tests.
type StoryIR struct {
	ID           string            `json:"id"`
	FeatureID    string            `json:"feature_id"`
	Name         string            `json:"name"`
	Requirements []RequirementIR   `json:"requirements"`
	Acceptance   []string          `json:"acceptance,omitempty"`
	Architecture []ArchComponentIR `json:"architecture,omitempty"`
	Tests        []TestIR          `json:"tests,omitempty"`
}

// FeatureIR represents a normalized product feature.
type FeatureIR struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Stories []StoryIR `json:"stories"`
}

// ReleaseIR represents a normalized product release milestone.
type ReleaseIR struct {
	Version string   `json:"version"`
	Scope   []string `json:"scope,omitempty"`
}

// ProductIR represents the normalized top-level product model.
type ProductIR struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Vision      string         `json:"vision,omitempty"`
	Users       []UserIR       `json:"users,omitempty"`
	Constraints []ConstraintIR `json:"constraints,omitempty"`
}

// EngineeringIR is the normalized, strongly-typed intermediate representation compiled
// from an FDL AST (SPEC-102 + SPEC-311), ready for deterministic processing or LLM inference.
type EngineeringIR struct {
	SchemaVersion  string                       `json:"schema_version"`
	Product        ProductIR                    `json:"product"`
	Features       []FeatureIR                  `json:"features"`
	Implementation map[string]map[string]string `json:"implementation,omitempty"`
	Releases       []ReleaseIR                  `json:"releases,omitempty"`
	Dependencies   []DependencyEdge             `json:"dependencies"`
}

// Hash computes a deterministic SHA-256 hash of the normalized EngineeringIR.
func (e *EngineeringIR) Hash() (string, error) {
	data, err := json.Marshal(e)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

// NormalizedJSON returns the deterministic JSON representation sent to AI providers.
func (e *EngineeringIR) NormalizedJSON() (string, error) {
	data, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// BuildEngineeringIR lowers a validated FDL DocumentNode AST into a normalized EngineeringIR.
func BuildEngineeringIR(doc *grammar.DocumentNode) (*EngineeringIR, error) {
	if doc == nil {
		return nil, fmt.Errorf("cannot build EngineeringIR from nil DocumentNode")
	}
	if doc.ProductName == "" {
		return nil, fmt.Errorf("DocumentNode has empty ProductName")
	}

	prodID := "prod:" + slug(doc.ProductName)
	irDoc := &EngineeringIR{
		SchemaVersion: "1.0",
		Product: ProductIR{
			ID:   prodID,
			Name: doc.ProductName,
		},
		Features:     make([]FeatureIR, 0, len(doc.Features)),
		Dependencies: make([]DependencyEdge, 0),
	}

	if doc.Vision != nil {
		irDoc.Product.Vision = doc.Vision.Text
	}

	if doc.Users != nil {
		for _, u := range doc.Users.Users {
			irDoc.Product.Users = append(irDoc.Product.Users, UserIR{
				ID:           "user:" + slug(u.Name),
				Name:         u.Name,
				Descriptions: append([]string(nil), u.Descriptions...),
			})
		}
	}

	if doc.Constraints != nil {
		for _, c := range doc.Constraints.Items {
			irDoc.Product.Constraints = append(irDoc.Product.Constraints, ConstraintIR{
				ID:           "constraint:" + slug(c.Name),
				Name:         c.Name,
				Value:        c.Value,
				Descriptions: append([]string(nil), c.Descriptions...),
			})
		}
	}

	for _, feat := range doc.Features {
		featID := "feat:" + slug(feat.Name)
		irDoc.Dependencies = append(irDoc.Dependencies, DependencyEdge{
			SourceID: prodID,
			TargetID: featID,
			Relation: RelationContains,
		})

		featIR := FeatureIR{
			ID:      featID,
			Name:    feat.Name,
			Stories: make([]StoryIR, 0, len(feat.Stories)),
		}

		for _, story := range feat.Stories {
			storyID := fmt.Sprintf("story:%s.%s", slug(feat.Name), slug(story.Name))
			irDoc.Dependencies = append(irDoc.Dependencies, DependencyEdge{
				SourceID: featID,
				TargetID: storyID,
				Relation: RelationContains,
			})

			storyIR := StoryIR{
				ID:           storyID,
				FeatureID:    featID,
				Name:         story.Name,
				Requirements: make([]RequirementIR, 0, len(story.Requirements)),
				Acceptance:   append([]string(nil), story.Acceptance...),
			}

			for i, req := range story.Requirements {
				reqID := fmt.Sprintf("req:%s.%s.%d", slug(feat.Name), slug(story.Name), i+1)
				storyIR.Requirements = append(storyIR.Requirements, RequirementIR{
					ID:          reqID,
					StoryID:     storyID,
					Description: req,
				})
				irDoc.Dependencies = append(irDoc.Dependencies, DependencyEdge{
					SourceID: storyID,
					TargetID: reqID,
					Relation: RelationContains,
				})
			}

			for i, arch := range story.Architecture {
				archPrefix := fmt.Sprintf("arch:%s.%s.%d", slug(feat.Name), slug(story.Name), i+1)
				archIR := lowerArchNode(archPrefix, arch)
				storyIR.Architecture = append(storyIR.Architecture, archIR)
				irDoc.Dependencies = append(irDoc.Dependencies, DependencyEdge{
					SourceID: archIR.ID,
					TargetID: storyID,
					Relation: RelationImplements,
				})
			}

			for i, tc := range story.Tests {
				testID := fmt.Sprintf("test:%s.%s.%d", slug(feat.Name), slug(story.Name), i+1)
				storyIR.Tests = append(storyIR.Tests, TestIR{
					ID:          testID,
					Kind:        tc.Kind,
					Description: tc.Description,
				})
				irDoc.Dependencies = append(irDoc.Dependencies, DependencyEdge{
					SourceID: testID,
					TargetID: storyID,
					Relation: RelationTests,
				})
			}

			featIR.Stories = append(featIR.Stories, storyIR)
		}

		irDoc.Features = append(irDoc.Features, featIR)
	}

	if doc.Implementation != nil {
		impl := make(map[string]map[string]string)
		for group, entries := range doc.Implementation.Groups {
			copied := make(map[string]string, len(entries))
			for k, v := range entries {
				copied[k] = v
			}
			impl[group] = copied
		}
		if len(doc.Implementation.Entries) > 0 {
			general := make(map[string]string, len(doc.Implementation.Entries))
			for k, v := range doc.Implementation.Entries {
				general[k] = v
			}
			impl["General"] = general
		}
		if len(impl) > 0 {
			irDoc.Implementation = impl
		}
	}

	if doc.Release != nil {
		for _, rv := range doc.Release.Versions {
			irDoc.Releases = append(irDoc.Releases, ReleaseIR{
				Version: rv.Version,
				Scope:   append([]string(nil), rv.Scope...),
			})
		}
	}

	return irDoc, nil
}

// BuildEngineeringIRArtifact lowers an FDL AST and wraps it in a SPEC-110 EngineeringArtifact.
func BuildEngineeringIRArtifact(doc *grammar.DocumentNode) (*EngineeringArtifact, *EngineeringIR, error) {
	engIR, err := BuildEngineeringIR(doc)
	if err != nil {
		return nil, nil, err
	}

	art, err := NewArtifact(
		"EngineeringIR",
		"v1.0.0",
		"Compiler: fenix.ir_builder@1.0",
		ArtifactRelations{},
		engIR,
	)
	if err != nil {
		return nil, nil, err
	}

	return art, engIR, nil
}

func lowerArchNode(prefix string, node *grammar.ArchitectureNode) ArchComponentIR {
	comp := ArchComponentIR{
		ID:   prefix,
		Name: node.Name,
	}
	for i, child := range node.Items {
		comp.Children = append(comp.Children, lowerArchNode(fmt.Sprintf("%s.%d", prefix, i+1), child))
	}
	return comp
}

func slug(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '_' || r == '.':
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "unnamed"
	}
	return b.String()
}
