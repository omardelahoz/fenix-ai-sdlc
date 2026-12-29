package runtime

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// DecisionRecord is a model-agnostic persisted record of a human approval, clarification answer,
// or explicit override so switching LLMs or restarting Fénix never loses prior decisions.
type DecisionRecord struct {
	ID        string `json:"id"`
	Timestamp string `json:"timestamp"`
	StageName string `json:"stage_name,omitempty"`
	Type      string `json:"type"` // human_gate, execution_guard, ask_user, override
	Actor     string `json:"actor,omitempty"`
	Question  string `json:"question,omitempty"`
	Decision  string `json:"decision"`
	Comment   string `json:"comment,omitempty"`
}

func decisionsFilePath(projectRoot string) string {
	return filepath.Join(projectRoot, "_fenix", "decisions.json")
}

func roadmapFilePath(projectRoot string) string {
	return filepath.Join(projectRoot, "_fenix", "ROADMAP.md")
}

func handoffContextFilePath(projectRoot string) string {
	return filepath.Join(projectRoot, "_fenix", "handoff-context.md")
}

// LoadDecisions reads persisted human decisions from _fenix/decisions.json.
func LoadDecisions(projectRoot string) ([]DecisionRecord, error) {
	if strings.TrimSpace(projectRoot) == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(decisionsFilePath(projectRoot))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []DecisionRecord
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// AppendDecision appends a decision record to _fenix/decisions.json.
func AppendDecision(projectRoot string, rec DecisionRecord) ([]DecisionRecord, error) {
	if strings.TrimSpace(projectRoot) == "" {
		return nil, fmt.Errorf("project_root is required")
	}
	if rec.Timestamp == "" {
		rec.Timestamp = time.Now().UTC().Format(time.RFC3339)
	}
	if rec.ID == "" {
		rec.ID = fmt.Sprintf("DEC-%d", time.Now().UTC().UnixNano())
	}
	if rec.Actor == "" {
		rec.Actor = "user"
	}
	existing, err := LoadDecisions(projectRoot)
	if err != nil {
		existing = nil
	}
	existing = append(existing, rec)
	p := decisionsFilePath(projectRoot)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return nil, err
	}
	raw, err := json.MarshalIndent(existing, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(p, raw, 0o644); err != nil {
		return nil, err
	}
	return existing, nil
}

// CollectWorkspaceInventory scans the real project disk (up to bounded limits) so any new LLM
// immediately sees where documentation, code, database migrations, and Fénix artifacts live.
func CollectWorkspaceInventory(projectRoot string) (hasGit bool, branch string, groups map[string][]string) {
	groups = make(map[string][]string)
	if _, err := os.Stat(filepath.Join(projectRoot, ".git")); err == nil {
		hasGit = true
		if out, err := exec.Command("git", "-C", projectRoot, "rev-parse", "--abbrev-ref", "HEAD").Output(); err == nil {
			branch = strings.TrimSpace(string(out))
		}
	}

	// Top-level key files
	if entries, err := os.ReadDir(projectRoot); err == nil {
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || strings.HasPrefix(name, ".") {
				continue
			}
			groups["root"] = append(groups["root"], name)
		}
	}
	sort.Strings(groups["root"])

	// Well-known subdirectories (bounded listing, skips build/dependency noise)
	skipDirs := map[string]bool{
		".git": true, "node_modules": true, "bin": true, "obj": true,
		".next": true, "dist": true, "build": true, ".dart_tool": true,
		"TestResults": true, "coverage": true,
	}
	for _, top := range []string{"docs", "Code", "infrastructure", "_fenix/artifacts"} {
		abs := filepath.Join(projectRoot, filepath.FromSlash(top))
		if _, err := os.Stat(abs); err != nil {
			continue
		}
		var files []string
		_ = filepath.WalkDir(abs, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if skipDirs[d.Name()] {
					return filepath.SkipDir
				}
				rel, _ := filepath.Rel(abs, p)
				if strings.Count(filepath.ToSlash(rel), "/") >= 3 {
					return filepath.SkipDir
				}
				return nil
			}
			if len(files) >= 35 {
				return filepath.SkipAll
			}
			rel, _ := filepath.Rel(projectRoot, p)
			files = append(files, filepath.ToSlash(rel))
			return nil
		})
		sort.Strings(files)
		if len(files) > 0 {
			groups[top] = files
		}
	}
	return hasGit, branch, groups
}

// WriteExecutionRoadmap generates/updates the living _fenix/ROADMAP.md checklist for the project.
func WriteExecutionRoadmap(plan *OrchestratorPlan, decisions []DecisionRecord) (string, error) {
	if plan == nil || strings.TrimSpace(plan.ProjectRoot) == "" {
		return "", nil
	}
	var b strings.Builder
	now := time.Now().UTC().Format(time.RFC3339)
	b.WriteString(fmt.Sprintf("# %s — Execution Roadmap (Living)\n\n", plan.ProjectName))
	b.WriteString(fmt.Sprintf("- **Updated:** `%s`\n", now))
	b.WriteString(fmt.Sprintf("- **Project Root / WorkDir:** `%s`\n", plan.ProjectRoot))
	b.WriteString(fmt.Sprintf("- **Plan Status:** `%s`\n", plan.Status))
	if plan.ExecutionMode != "" {
		b.WriteString(fmt.Sprintf("- **Execution Mode:** `%s`\n", plan.ExecutionMode))
	}
	if plan.RigorProfile != nil {
		round := plan.DefinitionRound
		if round <= 0 {
			round = 1
		}
		ov := ""
		if plan.DefinitionHumanOverride {
			ov = " (Human Override)"
		}
		b.WriteString(fmt.Sprintf("- **Rigor Track:** `%s` (threshold %d%%, round %d%s)\n", plan.RigorProfile.Track, plan.RigorProfile.Threshold, round, ov))
	}
	b.WriteString(fmt.Sprintf("- **Active Step:** `[%d]`", plan.ActiveStepIdx))
	if plan.ActiveStepIdx >= 0 && plan.ActiveStepIdx < len(plan.Steps) {
		st := plan.Steps[plan.ActiveStepIdx]
		b.WriteString(fmt.Sprintf(" **%s** (`%s` — `%s`)", st.StageName, st.AgentID, st.Status))
	}
	b.WriteString("\n\n")

	b.WriteString("## Stages Checklist\n\n")
	for i, st := range plan.Steps {
		box := "[ ]"
		switch st.Status {
		case "Completed":
			box = "[x]"
		case "Running":
			box = "[~]"
		case "AwaitingUser", "AwaitingGate", "AwaitingApproval", "Failed", "HandedOff":
			box = "[!]"
		}
		prov := ""
		if st.LastProvider != "" {
			prov = fmt.Sprintf(" · provider=`%s`", st.LastProvider)
		}
		b.WriteString(fmt.Sprintf("- %s `[%d]` **%s** (`%s`) — `%s`%s\n", box, i, st.StageName, st.AgentID, st.Status, prov))
		if st.LoopResult != nil {
			if st.LoopResult.Summary != "" {
				s := strings.ReplaceAll(st.LoopResult.Summary, "\n", " ")
				if len(s) > 220 {
					s = s[:220] + "…"
				}
				b.WriteString(fmt.Sprintf("  - Summary: %s\n", s))
			}
			if len(st.LoopResult.FilesTouched) > 0 {
				limit := len(st.LoopResult.FilesTouched)
				if limit > 8 {
					limit = 8
				}
				b.WriteString(fmt.Sprintf("  - Files touched: `%s`\n", strings.Join(st.LoopResult.FilesTouched[:limit], "`, `")))
			}
			if st.LoopResult.PendingQuestion != "" {
				b.WriteString(fmt.Sprintf("  - Pending question: %s\n", strings.ReplaceAll(st.LoopResult.PendingQuestion, "\n", " ")))
			}
			if st.LoopResult.Error != "" {
				errTail := st.LoopResult.Error
				if len(errTail) > 240 {
					errTail = "…" + errTail[len(errTail)-240:]
				}
				b.WriteString(fmt.Sprintf("  - Last error: `%s`\n", strings.ReplaceAll(errTail, "\n", " ")))
			}
		}
	}

	b.WriteString("\n## How to Continue\n\n")
	if plan.ActiveStepIdx >= 0 && plan.ActiveStepIdx < len(plan.Steps) {
		cur := plan.Steps[plan.ActiveStepIdx]
		b.WriteString(fmt.Sprintf("- Continue from stage **`[%d] %s`** (`%s`, status=`%s`).\n", plan.ActiveStepIdx, cur.StageName, cur.AgentID, cur.Status))
		b.WriteString("- Read `_fenix/handoff-context.md` and `_fenix/decisions.json` before acting; do NOT ask again for decisions already recorded below.\n")
	} else {
		b.WriteString("- All planned stages are complete or awaiting final review.\n")
	}

	b.WriteString("\n## Human Decisions & Approvals\n\n")
	if len(decisions) == 0 {
		b.WriteString("- *(No explicit decision records logged yet in `_fenix/decisions.json`.)*\n")
	} else {
		start := 0
		if len(decisions) > 20 {
			start = len(decisions) - 20
		}
		for _, d := range decisions[start:] {
			b.WriteString(fmt.Sprintf("- `%s` **%s** (%s, stage=`%s`): %s", d.Timestamp, d.Type, d.Actor, d.StageName, d.Decision))
			if d.Comment != "" {
				b.WriteString(fmt.Sprintf(" — %s", strings.ReplaceAll(d.Comment, "\n", " ")))
			}
			b.WriteString("\n")
		}
	}

	if len(plan.HandoffHistory) > 0 {
		b.WriteString("\n## Handoffs & Returns\n\n")
		for _, h := range plan.HandoffHistory {
			b.WriteString(fmt.Sprintf("- `%s` `[%d] %s` → `[%d] %s` (`%s`): %s\n", h.Timestamp, h.FromStepIdx, h.FromAgentID, h.ToStepIdx, h.ToAgentID, h.Kind, h.Reason))
		}
	}

	if plan.Readiness != nil {
		b.WriteString("\n" + plan.Readiness.FormatMarkdown() + "\n")
	}

	content := b.String()
	p := roadmapFilePath(plan.ProjectRoot)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		return "", err
	}
	return content, nil
}

// WriteContinuityArtifacts writes both _fenix/ROADMAP.md and _fenix/handoff-context.md and returns
// the compact Markdown continuity packet suitable for injection into any LLM provider.
func WriteContinuityArtifacts(plan *OrchestratorPlan, currentIdx int, decisions []DecisionRecord) (string, error) {
	if plan == nil || strings.TrimSpace(plan.ProjectRoot) == "" {
		return "", nil
	}
	_, _ = WriteExecutionRoadmap(plan, decisions)

	hasGit, branch, inv := CollectWorkspaceInventory(plan.ProjectRoot)
	var b strings.Builder
	b.WriteString(fmt.Sprintf("- Project: **%s** (`%s`)\n", plan.ProjectName, plan.ProjectRoot))
	b.WriteString(fmt.Sprintf("- WorkDir: `%s`\n", plan.ProjectRoot))
	if hasGit {
		b.WriteString(fmt.Sprintf("- Git: **initialized** (branch: `%s`)\n", branch))
	} else {
		b.WriteString("- Git: **not initialized** (do not fail solely because `git status` returns 128; note it in limitations)\n")
	}
	if plan.IsBrownfield {
		b.WriteString(fmt.Sprintf("- Mode: **Brownfield** (existing stacks: %s)\n", strings.Join(plan.DetectedStacks, ", ")))
	} else {
		b.WriteString("- Mode: **Greenfield**\n")
	}
	if len(plan.RequestedStacks) > 0 {
		b.WriteString(fmt.Sprintf("- Requested Stack: %s\n", strings.Join(plan.RequestedStacks, ", ")))
	}
	if plan.Preflight != nil {
		b.WriteString("\n" + plan.Preflight.FormatMarkdown() + "\n")
	}
	if plan.Readiness != nil {
		b.WriteString("\n" + plan.Readiness.FormatMarkdown() + "\n")
	} else if plan.RigorProfile != nil {
		round := plan.DefinitionRound
		if round <= 0 {
			round = 1
		}
		b.WriteString(fmt.Sprintf("\n### Adaptive Rigor Track (ADR-0025)\n- Track: **%s** (threshold: %d%%, round: %d, independent review: %v)\n",
			plan.RigorProfile.Track, plan.RigorProfile.Threshold, round, plan.RigorProfile.RequireIndependentReview))
	}

	b.WriteString("\n### Real Workspace Inventory (scanned from disk)\n")
	for _, key := range []string{"root", "docs", "infrastructure", "Code", "_fenix/artifacts"} {
		items := inv[key]
		if len(items) == 0 {
			continue
		}
		b.WriteString(fmt.Sprintf("- **%s** (%d shown): `%s`\n", key, len(items), strings.Join(items, "`, `")))
	}

	b.WriteString("\n### Authoritative DynamicOrchestrator Plan State (`_fenix/ROADMAP.md`)\n")
	b.WriteString("This plan (`_fenix/artifacts/orchestrator-plan.json` + `_fenix/ROADMAP.md`) is the live source of truth across ALL model switches and restarts. ")
	b.WriteString("Do NOT block or hand off asking for external `EngineeringIR`, `policy-manifest.json`, or SQLite approval rows when prior stages are marked `Completed` and deliverables exist on disk.\n")
	for i, st := range plan.Steps {
		marker := ""
		if i == currentIdx {
			marker = " ← current"
		}
		prov := ""
		if st.LastProvider != "" {
			prov = fmt.Sprintf(" [last=%s]", st.LastProvider)
		}
		b.WriteString(fmt.Sprintf("- [%d] **%s** (`%s`): `%s`%s%s\n", i, st.StageName, st.AgentID, st.Status, prov, marker))
	}

	if len(decisions) > 0 {
		b.WriteString("\n### Approved Decisions & User Clarifications (`_fenix/decisions.json`)\n")
		start := 0
		if len(decisions) > 15 {
			start = len(decisions) - 15
		}
		for _, d := range decisions[start:] {
			b.WriteString(fmt.Sprintf("- [%s] **%s** (`%s`): %s", d.Timestamp, d.Type, d.StageName, d.Decision))
			if d.Comment != "" {
				b.WriteString(fmt.Sprintf(" — %s", strings.ReplaceAll(d.Comment, "\n", " ")))
			}
			b.WriteString("\n")
		}
	}

	if currentIdx >= 0 && currentIdx < len(plan.Steps) {
		cur := plan.Steps[currentIdx]
		if cur.LoopResult != nil && (len(cur.LoopResult.FilesTouched) > 0 || cur.LoopResult.Error != "" || cur.LoopResult.Summary != "") {
			b.WriteString("\n### Previous Attempt Context (Resume Here)\n")
			if cur.LastProvider != "" {
				b.WriteString(fmt.Sprintf("- Previous provider: `%s`\n", cur.LastProvider))
			}
			if cur.LoopResult.Summary != "" {
				b.WriteString(fmt.Sprintf("- Summary: %s\n", cur.LoopResult.Summary))
			}
			if len(cur.LoopResult.FilesTouched) > 0 {
				b.WriteString(fmt.Sprintf("- Files already touched: `%s`\n", strings.Join(cur.LoopResult.FilesTouched, "`, `")))
			}
			if cur.LoopResult.Error != "" {
				tail := cur.LoopResult.Error
				if len(tail) > 500 {
					tail = "…" + tail[len(tail)-500:]
				}
				b.WriteString(fmt.Sprintf("- Previous error: `%s`\n", strings.ReplaceAll(tail, "\n", " ")))
			}
		}
	}

	if currentIdx > 0 {
		b.WriteString("\n### Completed Previous Steps\n")
		for i := 0; i < currentIdx; i++ {
			prev := plan.Steps[i]
			if prev.LoopResult != nil && prev.LoopResult.Summary != "" {
				s := prev.LoopResult.Summary
				if len(s) > 400 {
					s = s[:400] + "…"
				}
				b.WriteString(fmt.Sprintf("- **%s (%s)**: %s\n", prev.StageName, prev.AgentID, s))
			}
		}
	}

	content := b.String()
	p := handoffContextFilePath(plan.ProjectRoot)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return content, err
	}
	_ = os.WriteFile(p, []byte(content), 0o644)
	return content, nil
}
