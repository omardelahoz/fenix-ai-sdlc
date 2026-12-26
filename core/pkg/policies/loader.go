package policies

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// PolicySpec represents a shared engineering policy loaded from fenix-system/policies/*.md
// or a project/company override in <workspace>/.fenix/policies/*.md.
type PolicySpec struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Version     string   `json:"version"`
	Severity    string   `json:"severity"`
	AppliesTo   []string `json:"applies_to"`
	Body        string   `json:"body"`
	SourceFile  string   `json:"source_file"`
	SourceLayer string   `json:"source_layer"` // "system" or "project"
}

// AppliesToRole returns true if this policy targets "all" or matches the given role.
func (p *PolicySpec) AppliesToRole(role string) bool {
	if len(p.AppliesTo) == 0 {
		return true
	}
	normRole := strings.ToLower(strings.TrimSpace(role))
	for _, target := range p.AppliesTo {
		t := strings.ToLower(strings.TrimSpace(target))
		if t == "all" || t == "*" || (normRole != "" && t == normRole) {
			return true
		}
	}
	return false
}

// LoadPolicy parses a single Markdown policy file with optional YAML frontmatter.
func LoadPolicy(filePath string) (*PolicySpec, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read policy %s: %w", filePath, err)
	}

	spec := parsePolicyMarkdown(string(data), filePath)
	spec.SourceFile = filePath
	spec.SourceLayer = "system"
	return spec, nil
}

// LoadAllPolicies loads all *.md policy files from dir.
func LoadAllPolicies(dir string) ([]*PolicySpec, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("failed to read policies directory %s: %w", dir, err)
	}

	var list []*PolicySpec
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".md") {
			continue
		}
		spec, err := LoadPolicy(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		list = append(list, spec)
	}

	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	return list, nil
}

// LoadLayeredPolicies loads shared base policies from systemDir (e.g. fenix-system/policies)
// and overlays user/project policies from projectDir (e.g. <workspace>/.fenix/policies).
// Policies with a new ID are added; policies with an existing ID override the base policy.
func LoadLayeredPolicies(systemDir, projectDir string) ([]*PolicySpec, error) {
	byID := make(map[string]*PolicySpec)

	if systemDir != "" {
		if sysList, err := LoadAllPolicies(systemDir); err == nil {
			for _, p := range sysList {
				p.SourceLayer = "system"
				byID[p.ID] = p
			}
		}
	}

	if projectDir != "" {
		if projList, err := LoadAllPolicies(projectDir); err == nil {
			for _, p := range projList {
				p.SourceLayer = "project"
				byID[p.ID] = p
			}
		}
	}

	res := make([]*PolicySpec, 0, len(byID))
	for _, p := range byID {
		res = append(res, p)
	}
	sort.Slice(res, func(i, j int) bool { return res[i].ID < res[j].ID })
	return res, nil
}

// FilterForRole returns the subset of policies applicable to the given agent role.
func FilterForRole(list []*PolicySpec, role string) []*PolicySpec {
	var out []*PolicySpec
	for _, p := range list {
		if p.AppliesToRole(role) {
			out = append(out, p)
		}
	}
	return out
}

// ComposePromptSection formats applicable shared policies into a concise prompt block.
func ComposePromptSection(list []*PolicySpec) string {
	if len(list) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("## Shared Engineering Policies (MUST FOLLOW)\n")
	for _, p := range list {
		fmt.Fprintf(&b, "\n### %s [%s]\n", p.Name, p.Severity)
		b.WriteString(strings.TrimSpace(p.Body))
		b.WriteString("\n")
	}
	return strings.TrimSpace(b.String())
}

func parsePolicyMarkdown(content, filePath string) *PolicySpec {
	baseID := strings.TrimSuffix(filepath.Base(filePath), filepath.Ext(filePath))
	spec := &PolicySpec{
		ID:       baseID,
		Name:     baseID,
		Version:  "1.0.0",
		Severity: "required",
	}

	normalized := strings.ReplaceAll(content, "\r\n", "\n")
	if !strings.HasPrefix(normalized, "---\n") {
		spec.Body = strings.TrimSpace(normalized)
		for _, line := range strings.Split(normalized, "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "# ") && spec.Name == baseID {
				spec.Name = strings.TrimSpace(strings.TrimPrefix(trimmed, "# "))
			} else if strings.HasPrefix(trimmed, "Policy ID:") {
				if v := strings.TrimSpace(strings.TrimPrefix(trimmed, "Policy ID:")); v != "" {
					spec.ID = v
				}
			} else if strings.HasPrefix(trimmed, "Version:") {
				if v := strings.TrimSpace(strings.TrimPrefix(trimmed, "Version:")); v != "" {
					spec.Version = v
				}
			}
		}
		return spec
	}

	rest := normalized[4:]
	endIdx := strings.Index(rest, "\n---\n")
	sepLen := 5
	if endIdx < 0 {
		endIdx = strings.Index(rest, "\n---")
		sepLen = 4
	}
	if endIdx < 0 {
		spec.Body = strings.TrimSpace(normalized)
		return spec
	}

	fm := rest[:endIdx]
	spec.Body = strings.TrimSpace(rest[endIdx+sepLen:])

	inAppliesTo := false
	for _, line := range strings.Split(fm, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.HasPrefix(trimmed, "- ") && inAppliesTo {
			spec.AppliesTo = append(spec.AppliesTo, strings.TrimSpace(strings.TrimPrefix(trimmed, "- ")))
			continue
		}
		inAppliesTo = false
		parts := strings.SplitN(trimmed, ":", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		val := strings.TrimSpace(parts[1])
		switch key {
		case "id":
			if val != "" {
				spec.ID = val
			}
		case "name":
			if val != "" {
				spec.Name = val
			}
		case "version":
			if val != "" {
				spec.Version = val
			}
		case "severity":
			if val != "" {
				spec.Severity = val
			}
		case "applies_to":
			inAppliesTo = true
			if val != "" {
				spec.AppliesTo = append(spec.AppliesTo, val)
			}
		}
	}

	return spec
}
