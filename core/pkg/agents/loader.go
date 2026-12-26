package agents

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// AgentSpec represents a parsed agent definition from fenix-system/agents/<id>/
// or a project override in <workspace>/.fenix/agents/<id>/.
type AgentSpec struct {
	ID              string
	Name            string
	Version         string
	Role            string
	Level           string
	Owner           string
	Description     string
	Mission         string
	Priority        string
	Tags            []string
	ContextRequired []string
	OutputsRequired []string
	Forbidden       []string
	Allowed         []string
	Body            string
	Behavior        string
	Skills          string
	Checklist       string
	Validators      string
	Examples        string
	SourceDir       string
	SourceLayer     string // "system" or "project"
}

// SystemPrompt composes a deterministic system prompt from the agent's mission,
// body, behavioral rules, skills, checklist, validators, and constraints.
func (a *AgentSpec) SystemPrompt() string {
	var b strings.Builder
	fmt.Fprintf(&b, "You are %s (role: %s, level: %s).\n", a.Name, a.Role, a.Level)
	if a.Mission != "" {
		fmt.Fprintf(&b, "Mission: %s\n", a.Mission)
	}
	if a.Description != "" {
		fmt.Fprintf(&b, "Description: %s\n", a.Description)
	}
	if len(a.Forbidden) > 0 {
		fmt.Fprintf(&b, "Forbidden constraints: %s\n", strings.Join(a.Forbidden, ", "))
	}
	if len(a.OutputsRequired) > 0 {
		fmt.Fprintf(&b, "Required outputs: %s\n", strings.Join(a.OutputsRequired, ", "))
	}
	if a.Body != "" {
		b.WriteString("\n")
		b.WriteString(strings.TrimSpace(a.Body))
		b.WriteString("\n")
	}
	if a.Behavior != "" {
		b.WriteString("\n## Behavior & Guidelines\n")
		b.WriteString(strings.TrimSpace(a.Behavior))
		b.WriteString("\n")
	}
	if a.Checklist != "" {
		b.WriteString("\n## Quality Checklist\n")
		b.WriteString(strings.TrimSpace(a.Checklist))
		b.WriteString("\n")
	}
	if a.Validators != "" {
		b.WriteString("\n## Validators\n")
		b.WriteString(strings.TrimSpace(a.Validators))
		b.WriteString("\n")
	}
	return strings.TrimSpace(b.String())
}

// LoadAgent loads a single agent specification from a directory containing agent.md.
func LoadAgent(agentDir string) (*AgentSpec, error) {
	agentFile := filepath.Join(agentDir, "agent.md")
	data, err := os.ReadFile(agentFile)
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", agentFile, err)
	}

	spec, err := parseAgentMarkdown(string(data))
	if err != nil {
		return nil, fmt.Errorf("failed to parse %s: %w", agentFile, err)
	}
	spec.SourceDir = agentDir
	if spec.ID == "" {
		spec.ID = filepath.Base(agentDir)
	}

	// Load optional companion markdown files if present
	spec.Behavior = readOptionalFile(filepath.Join(agentDir, "behavior.md"))
	spec.Skills = readOptionalFile(filepath.Join(agentDir, "skills.md"))
	spec.Checklist = readOptionalFile(filepath.Join(agentDir, "checklist.md"))
	spec.Validators = readOptionalFile(filepath.Join(agentDir, "validators.md"))
	spec.Examples = readOptionalFile(filepath.Join(agentDir, "examples.md"))
	spec.SourceLayer = "system"

	return spec, nil
}

// LoadLayeredAgents loads base agents from systemDir (e.g. fenix-system/agents) and overlays
// project/user-defined agents from projectDir (e.g. <workspace>/.fenix/agents).
// Any project agent with a new ID is added; one with an existing ID overrides the base agent.
func LoadLayeredAgents(systemDir, projectDir string) ([]*AgentSpec, error) {
	byID := make(map[string]*AgentSpec)

	if systemDir != "" {
		if sysList, err := LoadAllAgents(systemDir); err == nil {
			for _, a := range sysList {
				a.SourceLayer = "system"
				byID[a.ID] = a
			}
		}
	}

	if projectDir != "" {
		if projList, err := LoadAllAgents(projectDir); err == nil {
			for _, a := range projList {
				a.SourceLayer = "project"
				byID[a.ID] = a
			}
		}
	}

	result := make([]*AgentSpec, 0, len(byID))
	for _, a := range byID {
		result = append(result, a)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].ID < result[j].ID
	})
	return result, nil
}

// ResolveForProcessor finds the best-matching AgentSpec for a WDL processor name.
func ResolveForProcessor(list []*AgentSpec, processorName string) *AgentSpec {
	if len(list) == 0 || processorName == "" {
		return nil
	}
	norm := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(processorName), "Processor"))
	if norm == "" {
		norm = strings.ToLower(strings.TrimSpace(processorName))
	}

	preferredIDs := map[string]string{
		"discovery":    "product-analyst",
		"requirements": "product-analyst",
		"analysis":     "product-analyst",
		"uiux":         "ui-ux-designer",
		"ux":           "ui-ux-designer",
		"design":       "ui-ux-designer",
		"architecture": "solution-architect",
		"backend":      "backend-developer",
		"development":  "backend-developer",
		"frontend":     "frontend-developer",
		"ui":           "frontend-developer",
		"database":     "database-expert",
		"migration":    "database-expert",
		"test":         "qa-engineer",
		"qa":           "qa-engineer",
		"codereview":   "code-reviewer",
		"review":       "code-reviewer",
		"security":     "code-reviewer",
		"deployment":   "devops-engineer",
		"devops":       "devops-engineer",
		"release":      "devops-engineer",
	}

	if targetID, ok := preferredIDs[norm]; ok {
		for _, a := range list {
			if strings.EqualFold(a.ID, targetID) {
				return a
			}
		}
	}

	// Fallback: match custom project agents by ID, Role, or Tag
	for _, a := range list {
		if strings.EqualFold(a.ID, norm) || strings.EqualFold(a.Role, norm) || strings.Contains(strings.ToLower(a.ID), norm) {
			return a
		}
		for _, tag := range a.Tags {
			if strings.EqualFold(tag, norm) {
				return a
			}
		}
	}
	return nil
}

// LoadAllAgents discovers and loads all agents under rootDir (e.g., fenix-system/agents).
func LoadAllAgents(rootDir string) ([]*AgentSpec, error) {
	entries, err := os.ReadDir(rootDir)
	if err != nil {
		return nil, fmt.Errorf("failed to read agents directory %s: %w", rootDir, err)
	}

	var list []*AgentSpec
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		agentDir := filepath.Join(rootDir, entry.Name())
		if _, statErr := os.Stat(filepath.Join(agentDir, "agent.md")); statErr != nil {
			continue
		}
		spec, loadErr := LoadAgent(agentDir)
		if loadErr != nil {
			return nil, loadErr
		}
		list = append(list, spec)
	}

	sort.Slice(list, func(i, j int) bool {
		return list[i].ID < list[j].ID
	})
	return list, nil
}

// FindAgent loads all agents from rootDir and returns the one matching id.
func FindAgent(rootDir, id string) (*AgentSpec, error) {
	all, err := LoadAllAgents(rootDir)
	if err != nil {
		return nil, err
	}
	for _, a := range all {
		if a.ID == id {
			return a, nil
		}
	}
	return nil, fmt.Errorf("agent %q not found in %s", id, rootDir)
}

func readOptionalFile(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// parseAgentMarkdown extracts YAML frontmatter (--- ... ---) and Markdown body without external deps.
func parseAgentMarkdown(content string) (*AgentSpec, error) {
	normalized := strings.ReplaceAll(content, "\r\n", "\n")
	if !strings.HasPrefix(normalized, "---\n") {
		return nil, fmt.Errorf("missing YAML frontmatter delimiter '---'")
	}

	rest := normalized[4:]
	endIdx := strings.Index(rest, "\n---\n")
	if endIdx < 0 {
		endIdx = strings.Index(rest, "\n---")
		if endIdx < 0 {
			return nil, fmt.Errorf("unterminated YAML frontmatter")
		}
	}

	frontmatter := rest[:endIdx]
	body := ""
	if endIdx+5 <= len(rest) {
		body = strings.TrimSpace(rest[endIdx+5:])
	}

	spec := &AgentSpec{Body: body}
	lines := strings.Split(frontmatter, "\n")

	var section, subSection, foldedField string
	var foldedLines []string

	flushFolded := func() {
		if foldedField == "" {
			return
		}
		val := strings.TrimSpace(strings.Join(foldedLines, " "))
		switch foldedField {
		case "description":
			spec.Description = val
		case "mission":
			spec.Mission = val
		}
		foldedField = ""
		foldedLines = nil
	}

	for _, raw := range lines {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		indent := countLeadingSpaces(raw)
		trimmed := strings.TrimSpace(raw)

		// Continuation of folded scalar (`description: >`, `mission: >`)
		if foldedField != "" && indent >= 2 {
			foldedLines = append(foldedLines, trimmed)
			continue
		}
		flushFolded()

		if indent == 0 {
			subSection = ""
			k, v := splitYAMLKeyVal(trimmed)
			section = k
			if v == ">" || v == "|" {
				foldedField = k
				continue
			}
			switch k {
			case "id":
				spec.ID = v
			case "name":
				spec.Name = v
			case "version":
				spec.Version = v
			case "role":
				spec.Role = v
			case "level":
				spec.Level = v
			case "owner":
				spec.Owner = v
			case "priority":
				spec.Priority = v
			case "description":
				spec.Description = v
			case "mission":
				spec.Mission = v
			}
			continue
		}

		if strings.HasPrefix(trimmed, "- ") {
			item := strings.TrimSpace(strings.TrimPrefix(trimmed, "- "))
			switch {
			case section == "tags":
				spec.Tags = append(spec.Tags, item)
			case section == "context" && subSection == "required":
				spec.ContextRequired = append(spec.ContextRequired, item)
			case section == "outputs" && subSection == "required":
				spec.OutputsRequired = append(spec.OutputsRequired, item)
			case section == "constraints" && subSection == "forbidden":
				spec.Forbidden = append(spec.Forbidden, item)
			case section == "constraints" && subSection == "allowed":
				spec.Allowed = append(spec.Allowed, item)
			}
			continue
		}

		if indent == 2 {
			k, _ := splitYAMLKeyVal(trimmed)
			subSection = k
		}
	}
	flushFolded()

	return spec, nil
}

func countLeadingSpaces(s string) int {
	n := 0
	for _, r := range s {
		if r == ' ' {
			n++
		} else {
			break
		}
	}
	return n
}

func splitYAMLKeyVal(line string) (string, string) {
	idx := strings.Index(line, ":")
	if idx < 0 {
		return strings.TrimSpace(line), ""
	}
	k := strings.TrimSpace(line[:idx])
	v := strings.TrimSpace(line[idx+1:])
	v = strings.Trim(v, `"'`)
	return k, v
}
