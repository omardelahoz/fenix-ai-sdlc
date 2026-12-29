package runtime

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/agents"
)

// StageResult is the versioned JSON contract written by a native CLI agent at the end of a stage (ADR-0026).
type StageResult struct {
	SchemaVersion        string            `json:"schema_version,omitempty"`
	Status               string            `json:"status"` // completed | ask_user | handoff | blocked
	Summary              string            `json:"summary"`
	FilesTouched         []string          `json:"files_touched,omitempty"`
	CommandsRun          []StageCommandRun `json:"commands_run,omitempty"`
	Handoff              *StageHandoff     `json:"handoff,omitempty"`
	Question             *StageQuestion    `json:"question,omitempty"`
	DisclosedLimitations []string          `json:"disclosed_limitations,omitempty"`
}

// StageCommandRun captures a command executed directly by a native CLI agent during a stage.
type StageCommandRun struct {
	Command  string `json:"command"`
	ExitCode int    `json:"exit_code"`
	Summary  string `json:"summary,omitempty"`
}

// StageHandoff describes an explicit transfer requested by a native CLI agent.
type StageHandoff struct {
	Target string `json:"target"`
	Reason string `json:"reason"`
}

// StageQuestion describes a clarifying question requested by a native CLI agent.
type StageQuestion struct {
	Text    string   `json:"text"`
	Options []string `json:"options,omitempty"`
}

// NativeCLIProfile defines how to invoke a subscription CLI provider once per stage in ProjectRoot.
type NativeCLIProfile struct {
	ProviderName string
	Binary       string
	BaseArgs     []string
	ModelFlag    string
	PromptFlag   string // If empty, brief is sent over stdin.
	Timeout      time.Duration
}

// ResolveNativeCLIProfile returns the least-privilege native execution profile for a CLI provider.
func ResolveNativeCLIProfile(providerName, agentID string) (NativeCLIProfile, bool) {
	readOnly := isReadOnlyRole(agentID)
	switch strings.ToLower(strings.TrimSpace(providerName)) {
	case "codex-cli":
		sandbox := "workspace-write"
		if readOnly {
			sandbox = "read-only"
		}
		return NativeCLIProfile{
			ProviderName: "codex-cli",
			Binary:       "codex",
			BaseArgs:     []string{"exec", "--sandbox", sandbox, "--skip-git-repo-check", "-"},
			ModelFlag:    "--model",
			Timeout:      15 * time.Minute,
		}, true
	case "claude-cli":
		return NativeCLIProfile{
			ProviderName: "claude-cli",
			Binary:       "claude",
			BaseArgs:     []string{"-p"},
			ModelFlag:    "--model",
			Timeout:      15 * time.Minute,
		}, true
	case "antigravity-cli":
		return NativeCLIProfile{
			ProviderName: "antigravity-cli",
			Binary:       "agy",
			BaseArgs:     []string{"--disable-slash-commands", "--output-format", "text"},
			ModelFlag:    "--model",
			PromptFlag:   "--print",
			Timeout:      15 * time.Minute,
		}, true
	case "gemini-cli":
		return NativeCLIProfile{
			ProviderName: "gemini-cli",
			Binary:       "gemini",
			BaseArgs:     []string{"-p", ""},
			ModelFlag:    "-m",
			Timeout:      15 * time.Minute,
		}, true
	default:
		return NativeCLIProfile{}, false
	}
}

func isReadOnlyRole(agentID string) bool {
	id := strings.ToLower(strings.TrimSpace(agentID))
	// Only code-reviewer stays strictly read-only. product-analyst and solution-architect
	// must author docs/product-requirements.md, backlog, ADRs, and blueprints inside ProjectRoot.
	return id == "code-reviewer"
}

// StageCommandExecutor abstracts subprocess execution for deterministic unit testing.
type StageCommandExecutor func(ctx context.Context, workDir, binary string, args []string, stdin string, onLine func(string)) (stdout string, stderr string, err error)

// NativeStageConfig configures a single stage-level invocation of a native CLI agent (ADR-0026).
type NativeStageConfig struct {
	Profile           NativeCLIProfile
	Model             string
	Agent             *agents.AgentSpec
	ProjectRoot       string
	StageName         string
	Goal              string
	ContinuityContext string
	ResultPath        string
	OnOutputLine      func(line string)
	ExecCommand       StageCommandExecutor
}

// StageResultPath returns the canonical path where a native stage writes its StageResult JSON.
func StageResultPath(projectRoot, stageName string) string {
	safe := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, strings.ToLower(strings.TrimSpace(stageName)))
	if safe == "" {
		safe = "stage"
	}
	return filepath.Join(projectRoot, "_fenix", "artifacts", "stage-result-"+safe+".json")
}

// BuildStageBrief builds the single, self-contained Markdown brief passed to a native CLI agent.
// Preserves the single skills.md per agent convention alongside agent.md, behavior.md, and checklist.md.
func BuildStageBrief(cfg NativeStageConfig) string {
	var b strings.Builder
	if cfg.Agent != nil {
		b.WriteString(fmt.Sprintf("# Agent Identity: %s (%s)\n", cfg.Agent.Name, cfg.Agent.ID))
		if cfg.Agent.Mission != "" {
			b.WriteString("Mission: " + cfg.Agent.Mission + "\n")
		}
		if cfg.Agent.Behavior != "" {
			b.WriteString("\n## Behavior & Rules\n" + strings.TrimSpace(cfg.Agent.Behavior) + "\n")
		}
		if cfg.Agent.Skills != "" {
			b.WriteString("\n## Skills\n" + strings.TrimSpace(cfg.Agent.Skills) + "\n")
		}
		if cfg.Agent.Checklist != "" {
			b.WriteString("\n## Verification Checklist\n" + strings.TrimSpace(cfg.Agent.Checklist) + "\n")
		}
	}

	b.WriteString(fmt.Sprintf("\n# Stage Assignment: %s\n%s\n", cfg.StageName, strings.TrimSpace(cfg.Goal)))
	if strings.TrimSpace(cfg.ContinuityContext) != "" {
		b.WriteString("\n# Continuity Context (`_fenix/handoff-context.md`)\n")
		b.WriteString(strings.TrimSpace(cfg.ContinuityContext) + "\n")
	}

	resPath := cfg.ResultPath
	if resPath == "" {
		resPath = StageResultPath(cfg.ProjectRoot, cfg.StageName)
	}
	b.WriteString("\n# Stage Completion Contract (REQUIRED)\n")
	b.WriteString(fmt.Sprintf("Work directly inside `%s`. Use your native parallel file reading, editing, and test execution tools to complete the entire stage coherently.\n", cfg.ProjectRoot))
	b.WriteString("Do NOT modify files outside the project root, expose secrets, or fabricate command results.\n")
	if cfg.Agent != nil && isReadOnlyRole(cfg.Agent.ID) {
		b.WriteString("Note: you are running in a read-only role. Do NOT modify source files; include the final valid JSON block directly in your final response (Fénix will parse it from stdout):\n")
	} else {
		b.WriteString(fmt.Sprintf("When finished (or if blocked / handing off / asking the user), write a valid JSON file to `%s` matching this schema (and also include the JSON block in your final response):\n", resPath))
	}
	b.WriteString("```json\n")
	b.WriteString(`{
  "schema_version": "1",
  "status": "completed | ask_user | handoff | blocked",
  "summary": "Concise summary of real work completed and observed checks",
  "files_touched": ["relative/path/to/file"],
  "commands_run": [{"command": "dotnet test", "exit_code": 0, "summary": "67/67 passed"}],
  "handoff": {"target": "agent-id", "reason": "only if status == handoff"},
  "question": {"text": "only if status == ask_user", "options": ["Option A", "Option B"]},
  "disclosed_limitations": []
}`)
	b.WriteString("\n```\n")
	return strings.ToValidUTF8(b.String(), "\uFFFD")
}

// ParseStageResult reads StageResult from resultPath first, falling back to fenced/raw JSON in stdout.
func ParseStageResult(resultPath, stdout string) (*StageResult, error) {
	if resultPath != "" {
		if raw, err := os.ReadFile(resultPath); err == nil && len(strings.TrimSpace(string(raw))) > 0 {
			if sr, err := decodeStageResultJSON(string(raw)); err == nil {
				return sr, nil
			}
		}
	}
	return decodeStageResultJSON(stdout)
}

func decodeStageResultJSON(raw string) (*StageResult, error) {
	candidate := strings.TrimSpace(raw)
	if idx := strings.LastIndex(candidate, "```json"); idx >= 0 {
		sub := candidate[idx+len("```json"):]
		if end := strings.Index(sub, "```"); end >= 0 {
			candidate = strings.TrimSpace(sub[:end])
		}
	} else if idx := strings.LastIndex(candidate, "```"); idx >= 0 {
		sub := candidate[idx+3:]
		if nl := strings.Index(sub, "\n"); nl >= 0 {
			sub = sub[nl+1:]
		}
		if end := strings.Index(sub, "```"); end >= 0 {
			candidate = strings.TrimSpace(sub[:end])
		}
	}
	start := strings.Index(candidate, "{")
	end := strings.LastIndex(candidate, "}")
	if start < 0 || end <= start {
		return nil, fmt.Errorf("no StageResult JSON found")
	}
	var sr StageResult
	if err := json.Unmarshal([]byte(candidate[start:end+1]), &sr); err != nil {
		return nil, err
	}
	if strings.TrimSpace(sr.Status) == "" {
		return nil, fmt.Errorf("StageResult missing required 'status' field")
	}
	return &sr, nil
}

// RunNativeStage runs a full stage through the native CLI agent once inside ProjectRoot.
func RunNativeStage(ctx context.Context, cfg NativeStageConfig) *AgentLoopResult {
	agentID := "agent"
	agentName := "Specialist Agent"
	if cfg.Agent != nil {
		agentID = cfg.Agent.ID
		agentName = cfg.Agent.Name
	}
	res := &AgentLoopResult{
		AgentID:   agentID,
		AgentName: agentName,
		Status:    AgentStatusFailed,
	}

	resultPath := cfg.ResultPath
	if resultPath == "" {
		resultPath = StageResultPath(cfg.ProjectRoot, cfg.StageName)
	}
	_ = os.MkdirAll(filepath.Dir(resultPath), 0o755)
	_ = os.Remove(resultPath) // ensure stale result from a previous attempt is never reused

	brief := BuildStageBrief(cfg)
	briefPath := filepath.Join(cfg.ProjectRoot, "_fenix", "artifacts", "stage-brief-"+strings.ToLower(strings.ReplaceAll(cfg.StageName, " ", "-"))+".md")
	_ = os.WriteFile(briefPath, []byte(brief), 0o644)

	timeout := cfg.Profile.Timeout
	if timeout <= 0 {
		timeout = 15 * time.Minute
	}
	execCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	args := append([]string(nil), cfg.Profile.BaseArgs...)
	if cfg.Model != "" && cfg.Profile.ModelFlag != "" {
		args = append([]string{cfg.Profile.ModelFlag, cfg.Model}, args...)
	}
	stdin := ""
	if cfg.Profile.PromptFlag != "" {
		argPayload := brief
		if len(brief) > 12000 {
			argPayload = fmt.Sprintf("Read the complete Stage Brief from %s, execute the stage inside %s, and write the final JSON report to %s.", briefPath, cfg.ProjectRoot, resultPath)
		}
		args = append(args, cfg.Profile.PromptFlag, argPayload)
	} else {
		stdin = brief
	}

	runner := cfg.ExecCommand
	if runner == nil {
		runner = defaultStageCommandExec
	}

	stdout, stderr, err := runner(execCtx, cfg.ProjectRoot, cfg.Profile.Binary, args, stdin, cfg.OnOutputLine)
	if err != nil {
		errText := strings.TrimSpace(stderr)
		if errText == "" {
			errText = err.Error()
		}
		if len(errText) > 2000 {
			errText = "…" + errText[len(errText)-2000:]
		}
		res.Error = fmt.Sprintf("native stage %s failed (%s): %s", cfg.StageName, cfg.Profile.ProviderName, errText)
		return res
	}

	sr, parseErr := ParseStageResult(resultPath, stdout)
	if parseErr != nil {
		tail := strings.TrimSpace(stdout)
		if len(tail) > 1200 {
			tail = "…" + tail[len(tail)-1200:]
		}
		res.Status = AgentStatusFailed
		res.Error = fmt.Sprintf("native stage %s exited 0 without valid StageResult (%v). Output tail: %s", cfg.StageName, parseErr, tail)
		return res
	}

	res.Summary = sr.Summary
	res.FilesTouched = sr.FilesTouched
	switch strings.ToLower(strings.TrimSpace(sr.Status)) {
	case "completed":
		res.Status = AgentStatusCompleted
	case "ask_user":
		res.Status = AgentStatusAwaitingUser
		if sr.Question != nil {
			res.PendingQuestion = sr.Question.Text
			res.PendingOptions = sr.Question.Options
		}
		if res.PendingQuestion == "" {
			res.PendingQuestion = sr.Summary
		}
	case "handoff":
		res.Status = AgentStatusHandedOff
		if sr.Handoff != nil {
			res.HandoffTarget = sr.Handoff.Target
			res.HandoffReason = sr.Handoff.Reason
		}
	case "blocked":
		res.Status = AgentStatusFailed
		res.Error = sr.Summary
	default:
		res.Status = AgentStatusFailed
		res.Error = fmt.Sprintf("unknown StageResult status %q", sr.Status)
	}
	return res
}

func defaultStageCommandExec(ctx context.Context, workDir, binary string, args []string, stdin string, onLine func(string)) (string, string, error) {
	cmd := exec.CommandContext(ctx, binary, args...)
	if workDir != "" {
		cmd.Dir = workDir
	}
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return "", "", err
	}
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		return "", "", err
	}
	if err := cmd.Start(); err != nil {
		return "", "", err
	}

	var outBuf, errBuf strings.Builder
	var mu sync.Mutex
	var wg sync.WaitGroup
	readStream := func(r io.Reader, dst *strings.Builder) {
		defer wg.Done()
		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for sc.Scan() {
			line := sc.Text()
			mu.Lock()
			dst.WriteString(line)
			dst.WriteByte('\n')
			mu.Unlock()
			if onLine != nil {
				onLine(line)
			}
		}
	}
	wg.Add(2)
	go readStream(stdoutPipe, &outBuf)
	go readStream(stderrPipe, &errBuf)
	wg.Wait()

	waitErr := cmd.Wait()
	return outBuf.String(), errBuf.String(), waitErr
}
