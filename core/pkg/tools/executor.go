package tools

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/boards"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/boards/azuredevops"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/envcheck"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/security"
)

const (
	maxReadBytes   = 32 * 1024
	maxReadOutput  = 24 * 1024
	maxOutputChars = 8000
	cmdTimeout     = 180 * time.Second
)

// ToolCall represents one action requested by an agent during its execution loop.
type ToolCall struct {
	Thought string         `json:"thought,omitempty"`
	Action  string         `json:"action"`
	Params  map[string]any `json:"params,omitempty"`
}

// ToolExecutionRecord captures the complete auditable trace of a single tool invocation.
type ToolExecutionRecord struct {
	Step           int       `json:"step"`
	AgentID        string    `json:"agent_id"`
	Tool           string    `json:"tool"`
	Thought        string    `json:"thought,omitempty"`
	Summary        string    `json:"summary"`
	GuardDecision  string    `json:"guard_decision"`
	GuardRuleID    string    `json:"guard_rule_id,omitempty"`
	Success        bool      `json:"success"`
	Output         string    `json:"output"`
	FilesTouched   []string  `json:"files_touched,omitempty"`
	ExitCode       int       `json:"exit_code,omitempty"`
	DurationMS     int64     `json:"duration_ms"`
	Timestamp      time.Time `json:"timestamp"`
	NeedsApproval  bool      `json:"needs_approval,omitempty"`
	NeedsUserInput bool      `json:"needs_user_input,omitempty"`
	Question       string    `json:"question,omitempty"`
	QuestionOpts   []string  `json:"question_options,omitempty"`
	HandoffTarget  string    `json:"handoff_target,omitempty"`
	HandoffReason  string    `json:"handoff_reason,omitempty"`
	Completed      bool      `json:"completed,omitempty"`
}

// Executor runs agent tool calls safely inside ProjectRoot under ExecutionGuard.
type Executor struct {
	ProjectRoot  string
	Guard        *security.ExecutionGuard
	AllowedTools map[string]bool
	EnvProbe     envcheck.ProbeFunc
	Board        boards.BoardProvider
	OnRecord     func(rec ToolExecutionRecord)
}

// NewExecutor creates a project-confined tool executor for the given role and permission policy.
func NewExecutor(projectRoot string, roleOrID string, policy security.PermissionPolicy) (*Executor, error) {
	guard, err := security.NewExecutionGuard(projectRoot)
	if err != nil {
		return nil, err
	}
	guard = guard.WithPolicy(policy)
	absRoot, err := filepath.Abs(filepath.Clean(projectRoot))
	if err != nil {
		return nil, err
	}
	allowed := make(map[string]bool)
	for _, d := range AllowedToolsForRole(roleOrID) {
		allowed[d.Name] = true
	}
	return &Executor{
		ProjectRoot:  absRoot,
		Guard:        guard,
		AllowedTools: allowed,
	}, nil
}

// Execute validates permissions via ExecutionGuard, runs the tool, and emits a ToolExecutionRecord.
func (e *Executor) Execute(ctx context.Context, step int, agentID string, call ToolCall) ToolExecutionRecord {
	start := time.Now().UTC()
	rec := ToolExecutionRecord{
		Step:      step,
		AgentID:   agentID,
		Tool:      strings.TrimSpace(call.Action),
		Thought:   strings.TrimSpace(call.Thought),
		Timestamp: start,
	}
	defer func() {
		rec.DurationMS = time.Since(start).Milliseconds()
		limit := maxOutputChars
		if rec.Tool == ToolReadFile {
			limit = maxReadOutput
		}
		if out, truncated := sanitizeAndTruncateUTF8(rec.Output, limit); truncated {
			rec.Output = out + "\n... [output truncated]"
		} else {
			rec.Output = out
		}
		if e.OnRecord != nil {
			e.OnRecord(rec)
		}
	}()

	if !e.AllowedTools[rec.Tool] {
		rec.GuardDecision = string(security.DecisionDeny)
		rec.GuardRuleID = "TOOL-NOT-ALLOWED"
		rec.Summary = fmt.Sprintf("Herramienta no permitida para %s: %s", agentID, rec.Tool)
		rec.Output = fmt.Sprintf("tool %q is not permitted for agent %q", rec.Tool, agentID)
		return rec
	}

	switch rec.Tool {
	case ToolListDir:
		e.execListDir(&rec, call.Params)
	case ToolReadFile:
		e.execReadFile(&rec, call.Params)
	case ToolWriteFile:
		e.execWriteFile(&rec, call.Params)
	case ToolPatchFile:
		e.execPatchFile(&rec, call.Params)
	case ToolRunCommand:
		e.execRunCommand(ctx, &rec, call.Params)
	case ToolCheckEnvironment:
		e.execCheckEnv(ctx, &rec, call.Params)
	case ToolAskUser:
		e.execAskUser(&rec, call.Params)
	case ToolHandoff:
		e.execHandoff(&rec, call.Params)
	case ToolBoardSync:
		e.execBoardSync(ctx, &rec, call.Params)
	case ToolCompleteTask:
		e.execCompleteTask(&rec, call.Params)
	default:
		rec.GuardDecision = string(security.DecisionDeny)
		rec.Summary = fmt.Sprintf("Herramienta desconocida: %s", rec.Tool)
		rec.Output = "unknown tool"
	}
	return rec
}

func (e *Executor) resolveTarget(rel string) string {
	rel = strings.TrimSpace(rel)
	if rel == "" || rel == "." {
		return e.ProjectRoot
	}
	if filepath.IsAbs(rel) {
		return filepath.Clean(rel)
	}
	return filepath.Join(e.ProjectRoot, rel)
}

func (e *Executor) checkGuard(rec *ToolExecutionRecord, req security.ActionRequest) bool {
	verdict := e.Guard.Evaluate(req)
	rec.GuardDecision = string(verdict.Decision)
	rec.GuardRuleID = verdict.RuleID
	switch verdict.Decision {
	case security.DecisionAllow:
		return true
	case security.DecisionAsk:
		rec.NeedsApproval = true
		rec.Output = fmt.Sprintf("Action requires human approval (%s): %s", verdict.RuleID, verdict.Reason)
		return false
	default:
		rec.Output = fmt.Sprintf("Action blocked by ExecutionGuard (%s): %s", verdict.RuleID, verdict.Reason)
		return false
	}
}

func (e *Executor) execListDir(rec *ToolExecutionRecord, params map[string]any) {
	rel := strParam(params, "path")
	target := e.resolveTarget(rel)
	rec.Summary = fmt.Sprintf("Listó directorio %s", displayRel(e.ProjectRoot, target))
	if !e.checkGuard(rec, security.ActionRequest{Kind: security.ActionReadFile, TargetPath: target}) {
		return
	}
	entries, err := os.ReadDir(target)
	if err != nil {
		rec.Output = err.Error()
		return
	}
	var lines []string
	for _, entry := range entries {
		name := entry.Name()
		if name == ".git" || name == "node_modules" || name == "_fenix" {
			continue
		}
		if entry.IsDir() {
			lines = append(lines, name+"/")
		} else {
			lines = append(lines, name)
		}
	}
	rec.Success = true
	if len(lines) == 0 {
		rec.Output = "(empty directory)"
	} else {
		rec.Output = strings.Join(lines, "\n")
	}
}

func (e *Executor) execReadFile(rec *ToolExecutionRecord, params map[string]any) {
	rel := strParam(params, "path")
	if rel == "" {
		rec.Output = "path parameter is required"
		return
	}
	target := e.resolveTarget(rel)
	rec.Summary = fmt.Sprintf("Leyó %s", displayRel(e.ProjectRoot, target))
	if !e.checkGuard(rec, security.ActionRequest{Kind: security.ActionReadFile, TargetPath: target}) {
		return
	}
	data, err := os.ReadFile(target)
	if err != nil {
		rec.Output = err.Error()
		return
	}
	if len(data) > maxReadBytes {
		cut := maxReadBytes
		for cut > 0 && !utf8.RuneStart(data[cut]) {
			cut--
		}
		data = append(bytes.ToValidUTF8(data[:cut], []byte("\uFFFD")), []byte("\n... [file truncated]")...)
	} else {
		data = bytes.ToValidUTF8(data, []byte("\uFFFD"))
	}
	rec.Success = true
	rec.Output = string(data)
}

func (e *Executor) execWriteFile(rec *ToolExecutionRecord, params map[string]any) {
	rel := strParam(params, "path")
	content := strParam(params, "content")
	if rel == "" {
		rec.Output = "path parameter is required"
		return
	}
	target := e.resolveTarget(rel)
	disp := displayRel(e.ProjectRoot, target)
	rec.Summary = fmt.Sprintf("Escribió %s (%d bytes)", disp, len(content))
	if !e.checkGuard(rec, security.ActionRequest{Kind: security.ActionWriteFile, TargetPath: target}) {
		return
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		rec.Output = err.Error()
		return
	}
	if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
		rec.Output = err.Error()
		return
	}
	rec.Success = true
	rec.FilesTouched = []string{disp}
	rec.Output = fmt.Sprintf("wrote %d bytes to %s", len(content), disp)
}

func (e *Executor) execPatchFile(rec *ToolExecutionRecord, params map[string]any) {
	rel := strParam(params, "path")
	oldText := strParam(params, "target")
	newText := strParam(params, "replacement")
	if rel == "" || oldText == "" {
		rec.Output = "path and target parameters are required"
		return
	}
	target := e.resolveTarget(rel)
	disp := displayRel(e.ProjectRoot, target)
	rec.Summary = fmt.Sprintf("Modificó %s", disp)
	if !e.checkGuard(rec, security.ActionRequest{Kind: security.ActionWriteFile, TargetPath: target}) {
		return
	}
	raw, err := os.ReadFile(target)
	if err != nil {
		rec.Output = err.Error()
		return
	}
	src := string(raw)
	if !strings.Contains(src, oldText) {
		rec.Output = fmt.Sprintf("target snippet not found in %s", disp)
		return
	}
	updated := strings.Replace(src, oldText, newText, 1)
	if err := os.WriteFile(target, []byte(updated), 0o644); err != nil {
		rec.Output = err.Error()
		return
	}
	rec.Success = true
	rec.FilesTouched = []string{disp}
	rec.Output = fmt.Sprintf("patched %s successfully", disp)
}

func (e *Executor) execRunCommand(ctx context.Context, rec *ToolExecutionRecord, params map[string]any) {
	cmdBin := strParam(params, "command")
	args := strSliceParam(params, "args")
	if cmdBin == "" {
		rec.Output = "command parameter is required"
		return
	}
	rec.Summary = fmt.Sprintf("Ejecutó: %s %s", cmdBin, strings.Join(args, " "))
	if !e.checkGuard(rec, security.ActionRequest{
		Kind:       security.ActionRunCommand,
		TargetPath: e.ProjectRoot,
		Command:    cmdBin,
		Args:       args,
	}) {
		return
	}

	tctx, cancel := context.WithTimeout(ctx, cmdTimeout)
	defer cancel()
	cmd := exec.CommandContext(tctx, cmdBin, args...)
	cmd.Dir = e.ProjectRoot
	if strings.EqualFold(filepath.Base(cmdBin), "go") || strings.EqualFold(filepath.Base(cmdBin), "go.exe") {
		cmd.Env = append(os.Environ(), "GOWORK=off")
	}
	out, err := cmd.CombinedOutput()
	rec.Output = strings.TrimSpace(strings.ToValidUTF8(string(out), "\uFFFD"))
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			rec.ExitCode = exitErr.ExitCode()
		} else {
			rec.ExitCode = 1
		}
		if rec.Output == "" {
			rec.Output = err.Error()
		}
		return
	}
	rec.Success = true
	rec.ExitCode = 0
}

func (e *Executor) execCheckEnv(ctx context.Context, rec *ToolExecutionRecord, params map[string]any) {
	stacks := strSliceParam(params, "required_stacks")
	rec.GuardDecision = string(security.DecisionAllow)
	rec.Summary = fmt.Sprintf("Verificó entorno local (%s)", strings.Join(stacks, ", "))
	if len(stacks) == 0 {
		rec.Summary = "Verificó entorno local del equipo"
	}
	rep := envcheck.RunPreflightWithProbe(ctx, stacks, e.EnvProbe)
	rec.Success = true
	rec.Output = rep.FormatMarkdown()
}

func (e *Executor) execAskUser(rec *ToolExecutionRecord, params map[string]any) {
	q := strParam(params, "question")
	opts := strSliceParam(params, "options")
	rec.GuardDecision = string(security.DecisionAllow)
	rec.NeedsUserInput = true
	rec.Question = q
	rec.QuestionOpts = opts
	rec.Success = true
	rec.Summary = fmt.Sprintf("Solicitó aclaración al usuario: %s", q)
	rec.Output = q
}

func (e *Executor) execHandoff(rec *ToolExecutionRecord, params map[string]any) {
	target := strParam(params, "target_agent")
	reason := strParam(params, "reason")
	rec.GuardDecision = string(security.DecisionAllow)
	rec.HandoffTarget = target
	rec.HandoffReason = reason
	rec.Success = true
	rec.Summary = fmt.Sprintf("Transfirió tarea a %s: %s", target, reason)
	rec.Output = reason
}

func (e *Executor) execBoardSync(ctx context.Context, rec *ToolExecutionRecord, params map[string]any) {
	op := strings.ToLower(strings.TrimSpace(strParam(params, "op")))
	if op == "" {
		op = "create_work_item"
	}
	if op == "create_project" {
		if !strings.Contains(strings.ToLower(rec.AgentID), "devops") {
			rec.GuardDecision = string(security.DecisionDeny)
			rec.GuardRuleID = "ROLE-BOUNDARY-DEVOPS-ONLY"
			rec.Summary = fmt.Sprintf("Bloqueado: %s no tiene rol para crear proyectos en Azure DevOps", rec.AgentID)
			rec.Output = "role boundary violation: only devops-engineer may provision Azure DevOps projects — call handoff(target_agent=\"devops-engineer\", reason=\"Create Azure DevOps project\")"
			return
		}
		org := strParam(params, "organization_url")
		proj := strParam(params, "project")
		repo := strParam(params, "repository")
		desc := strParam(params, "description")
		rec.Summary = fmt.Sprintf("Creó proyecto %q en Azure DevOps", proj)
		if !e.checkGuard(rec, security.ActionRequest{
			Kind:        security.ActionBoardOp,
			TargetPath:  e.ProjectRoot,
			BoardAction: op,
		}) {
			return
		}
		cli := e.Board
		if cli == nil && org != "" && proj != "" {
			var err error
			cli, err = azuredevops.NewClient(boards.Config{
				Provider:        "azuredevops",
				OrganizationURL: org,
				Project:         proj,
				Repository:      repo,
				Enabled:         true,
			})
			if err != nil {
				rec.Output = err.Error()
				return
			}
			e.Board = cli
		}
		if cli == nil {
			rec.Output = "organization_url and project are required to create an Azure DevOps project"
			return
		}
		if err := cli.CreateProject(ctx, desc); err != nil {
			rec.Output = err.Error()
			return
		}
		rec.Success = true
		rec.Output = fmt.Sprintf("Azure DevOps project %q provisioned successfully (Git + Agile). You may now handoff back to product-analyst.", proj)
		return
	}

	if op == "configure_board" {
		org := strParam(params, "organization_url")
		proj := strParam(params, "project")
		repo := strParam(params, "repository")
		rec.Summary = fmt.Sprintf("Configuró conexión con Azure DevOps (%s)", proj)
		if !e.checkGuard(rec, security.ActionRequest{
			Kind:        security.ActionBoardOp,
			TargetPath:  e.ProjectRoot,
			BoardAction: op,
		}) {
			return
		}
		cli, err := azuredevops.NewClient(boards.Config{
			Provider:        "azuredevops",
			OrganizationURL: org,
			Project:         proj,
			Repository:      repo,
			Enabled:         true,
		})
		if err != nil {
			rec.Output = err.Error() + " (ensure `az login` is active on this machine)"
			return
		}
		if err := cli.ValidateConnection(ctx); err != nil {
			rec.Output = fmt.Sprintf("could not connect to Azure DevOps: %v", err)
			return
		}
		e.Board = cli
		rec.Success = true
		rec.Output = fmt.Sprintf("Connected to Azure DevOps project %q (%s). You can now call board_sync with create_work_item, update_state, or create_pr.", proj, org)
		return
	}

	if op == "create_pr" {
		src := strParam(params, "source_branch")
		rec.Summary = fmt.Sprintf("Creó Pull Request en Board/Repo (%s)", src)
		if !e.checkGuard(rec, security.ActionRequest{
			Kind:       security.ActionGitOp,
			TargetPath: e.ProjectRoot,
			GitOp:      "create-pr",
			GitBranch:  src,
		}) {
			return
		}
		if e.Board == nil {
			rec.Output = "board provider not configured (configure Azure DevOps in Settings)"
			return
		}
		pr, err := e.Board.CreatePullRequest(ctx, boards.PullRequestRequest{
			Title:        strParam(params, "title"),
			Description:  strParam(params, "description"),
			SourceBranch: src,
			TargetBranch: strParam(params, "target_branch"),
			WorkItemIDs:  strSliceParam(params, "work_item_ids"),
		})
		if err != nil {
			rec.Output = err.Error()
			return
		}
		rec.Success = true
		rec.Summary = fmt.Sprintf("Abrió PR #%s: %s", pr.ID, pr.Title)
		rec.Output = fmt.Sprintf("Pull Request #%s created (%s): %s", pr.ID, pr.Status, pr.URL)
		return
	}

	rec.Summary = fmt.Sprintf("Sincronizó Azure Boards (%s)", op)
	if !e.checkGuard(rec, security.ActionRequest{
		Kind:        security.ActionBoardOp,
		TargetPath:  e.ProjectRoot,
		BoardAction: op,
	}) {
		return
	}
	if e.Board == nil {
		rec.Output = "board provider not configured (configure Azure DevOps in Settings)"
		return
	}

	switch op {
	case "create_work_item":
		wi, err := e.Board.CreateWorkItem(ctx, boards.WorkItemRequest{
			Type:        strParam(params, "type"),
			Title:       strParam(params, "title"),
			Description: strParam(params, "description"),
			ParentID:    strParam(params, "parent_id"),
			Tags:        strSliceParam(params, "tags"),
		})
		if err != nil {
			rec.Output = err.Error()
			return
		}
		rec.Success = true
		rec.Summary = fmt.Sprintf("Creó %s #%s en Board: %s", wi.Type, wi.ID, wi.Title)
		rec.Output = fmt.Sprintf("Created %s #%s (%s): %s", wi.Type, wi.ID, wi.State, wi.URL)
	case "update_state":
		id := strParam(params, "id")
		state := strParam(params, "state")
		comment := strParam(params, "comment")
		if err := e.Board.UpdateWorkItemState(ctx, id, state, comment); err != nil {
			rec.Output = err.Error()
			return
		}
		rec.Success = true
		rec.Summary = fmt.Sprintf("Movió Work Item #%s a estado %s", id, state)
		rec.Output = fmt.Sprintf("Work Item #%s updated to state %s", id, state)
	default:
		rec.Output = fmt.Sprintf("unsupported board_sync op %q", op)
	}
}

func (e *Executor) execCompleteTask(rec *ToolExecutionRecord, params map[string]any) {
	summary := strParam(params, "summary")
	rec.GuardDecision = string(security.DecisionAllow)
	rec.Completed = true
	rec.Success = true
	rec.Summary = "Marcó tarea como lista para autoverificación"
	rec.Output = summary
}

func strParam(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

func strSliceParam(m map[string]any, key string) []string {
	if m == nil {
		return nil
	}
	raw, ok := m[key]
	if !ok || raw == nil {
		return nil
	}
	switch v := raw.(type) {
	case []string:
		return v
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s := strings.TrimSpace(fmt.Sprint(item)); s != "" {
				out = append(out, s)
			}
		}
		return out
	case string:
		if strings.TrimSpace(v) == "" {
			return nil
		}
		return []string{strings.TrimSpace(v)}
	default:
		return nil
	}
}

func displayRel(root, target string) string {
	rel, err := filepath.Rel(root, target)
	if err != nil || strings.HasPrefix(rel, "..") {
		return target
	}
	return filepath.ToSlash(rel)
}

// sanitizeAndTruncateUTF8 replaces invalid UTF-8 sequences with U+FFFD and
// truncates to at most maxBytes without splitting a multi-byte UTF-8 rune.
func sanitizeAndTruncateUTF8(s string, maxBytes int) (string, bool) {
	s = strings.ToValidUTF8(s, "\uFFFD")
	if len(s) <= maxBytes {
		return s, false
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut], true
}
