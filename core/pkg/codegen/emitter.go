package codegen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// GeneratedFile represents a single source file emitted by Fénix (SPEC-311).
type GeneratedFile struct {
	Path     string `json:"path"`
	Language string `json:"language,omitempty"`
	Purpose  string `json:"purpose,omitempty"`
	Content  string `json:"content"`
}

// CodeBundle is the structured set of files emitted from an EngineeringIR.
type CodeBundle struct {
	ProductName string          `json:"product_name"`
	Summary     string          `json:"summary,omitempty"`
	Files       []GeneratedFile `json:"files"`
}

// ChangeAction describes the filesystem effect of emitting a file.
type ChangeAction string

const (
	ActionCreate    ChangeAction = "CREATE"
	ActionUpdate    ChangeAction = "UPDATE"
	ActionUnchanged ChangeAction = "UNCHANGED"
)

// FileChange summarizes a planned or applied file write.
type FileChange struct {
	Path    string       `json:"path"`
	Action  ChangeAction `json:"action"`
	Lines   int          `json:"lines"`
	Bytes   int          `json:"bytes"`
	Purpose string       `json:"purpose,omitempty"`
}

// ParseCodeBundle extracts and validates a CodeBundle JSON object from raw LLM output,
// tolerating Markdown code fences (```json ... ```) or surrounding prose.
func ParseCodeBundle(raw string) (*CodeBundle, error) {
	cleaned := extractJSONPayload(raw)
	if cleaned == "" {
		return nil, fmt.Errorf("no JSON object found in code generator output")
	}

	var bundle CodeBundle
	if err := json.Unmarshal([]byte(cleaned), &bundle); err != nil {
		return nil, fmt.Errorf("failed to parse CodeBundle JSON: %w", err)
	}
	if len(bundle.Files) == 0 {
		return nil, fmt.Errorf("CodeBundle contains 0 files")
	}
	for i, f := range bundle.Files {
		if strings.TrimSpace(f.Path) == "" {
			return nil, fmt.Errorf("CodeBundle file[%d] has empty path", i)
		}
	}
	return &bundle, nil
}

func extractJSONPayload(raw string) string {
	s := strings.TrimSpace(raw)
	// Strip ```json ... ``` or ``` ... ``` fences if present
	if idx := strings.Index(s, "```"); idx >= 0 {
		after := s[idx+3:]
		if nl := strings.Index(after, "\n"); nl >= 0 {
			after = after[nl+1:]
		}
		if end := strings.Index(after, "```"); end >= 0 {
			candidate := strings.TrimSpace(after[:end])
			if strings.HasPrefix(candidate, "{") {
				return candidate
			}
		}
	}

	start := strings.Index(s, "{")
	end := strings.LastIndex(s, "}")
	if start >= 0 && end > start {
		return strings.TrimSpace(s[start : end+1])
	}
	return ""
}

// ValidateRelativePath ensures relPath resolves strictly inside targetDir (no path traversal or .git writes).
func ValidateRelativePath(targetDir, relPath string) (string, error) {
	cleaned := strings.TrimSpace(relPath)
	if cleaned == "" {
		return "", fmt.Errorf("empty file path")
	}
	if filepath.IsAbs(cleaned) || strings.HasPrefix(cleaned, "/") || strings.HasPrefix(cleaned, `\`) {
		return "", fmt.Errorf("absolute path %q is not allowed", relPath)
	}
	// Block Windows drive letters (e.g. C:\foo) even on non-Windows OS
	if len(cleaned) >= 2 && cleaned[1] == ':' {
		return "", fmt.Errorf("drive-qualified path %q is not allowed", relPath)
	}

	normalized := filepath.Clean(filepath.FromSlash(cleaned))
	if normalized == "." || normalized == ".." || strings.HasPrefix(normalized, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path traversal %q is not allowed", relPath)
	}

	parts := strings.Split(filepath.ToSlash(normalized), "/")
	for _, p := range parts {
		if p == ".git" {
			return "", fmt.Errorf("writing inside .git (%q) is not allowed", relPath)
		}
	}

	absTarget, err := filepath.Abs(targetDir)
	if err != nil {
		return "", err
	}
	absDest := filepath.Join(absTarget, normalized)
	relCheck, err := filepath.Rel(absTarget, absDest)
	if err != nil || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("resolved path %q escapes target directory %q", relPath, targetDir)
	}

	return absDest, nil
}

// WritePlan computes a dry-run preview of what ApplyBundle would create or update without modifying disk.
func WritePlan(targetDir string, bundle *CodeBundle) ([]FileChange, error) {
	if bundle == nil {
		return nil, fmt.Errorf("bundle is nil")
	}

	changes := make([]FileChange, 0, len(bundle.Files))
	for _, f := range bundle.Files {
		absPath, err := ValidateRelativePath(targetDir, f.Path)
		if err != nil {
			return nil, err
		}

		action := ActionCreate
		if existing, readErr := os.ReadFile(absPath); readErr == nil {
			if bytes.Equal(existing, []byte(f.Content)) {
				action = ActionUnchanged
			} else {
				action = ActionUpdate
			}
		}

		changes = append(changes, FileChange{
			Path:    filepath.ToSlash(filepath.Clean(filepath.FromSlash(f.Path))),
			Action:  action,
			Lines:   countLines(f.Content),
			Bytes:   len(f.Content),
			Purpose: f.Purpose,
		})
	}
	return changes, nil
}

// ApplyBundle safely writes all files in bundle into targetDir and returns the list of FileChanges.
func ApplyBundle(targetDir string, bundle *CodeBundle) ([]FileChange, error) {
	changes, err := WritePlan(targetDir, bundle)
	if err != nil {
		return nil, err
	}

	for i, f := range bundle.Files {
		if changes[i].Action == ActionUnchanged {
			continue
		}
		absPath, err := ValidateRelativePath(targetDir, f.Path)
		if err != nil {
			return nil, err
		}
		if err := os.MkdirAll(filepath.Dir(absPath), 0o755); err != nil {
			return nil, fmt.Errorf("failed to create directory for %s: %w", f.Path, err)
		}
		if err := os.WriteFile(absPath, []byte(f.Content), 0o644); err != nil {
			return nil, fmt.Errorf("failed to write %s: %w", f.Path, err)
		}
	}
	return changes, nil
}

func countLines(s string) int {
	if s == "" {
		return 0
	}
	return strings.Count(s, "\n") + 1
}
