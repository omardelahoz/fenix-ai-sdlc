package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/agents"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/contracts"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/tools"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/validators"
)

// AgentLoopStatus describes the terminal or paused state of a multi-turn agent run.
type AgentLoopStatus string

const (
	AgentStatusCompleted        AgentLoopStatus = "Completed"
	AgentStatusAwaitingUser     AgentLoopStatus = "AwaitingUser"
	AgentStatusAwaitingApproval AgentLoopStatus = "AwaitingApproval"
	AgentStatusHandedOff        AgentLoopStatus = "HandedOff"
	AgentStatusFailed           AgentLoopStatus = "Failed"
)

// AgentVerifier runs deterministic checks (build, tests, security, policies) when an agent calls complete_task.
type AgentVerifier func(ctx context.Context, res *AgentLoopResult) []validators.ValidationEvidence

// AgentLoopConfig configures a single specialist agent's autonomous tool-use loop (ADR-0023).
type AgentLoopConfig struct {
	Agent            *agents.AgentSpec
	Provider         contracts.AIProvider
	Executor         *tools.Executor
	ProjectRoot      string
	Goal             string
	ContextMarkdown  string
	MaxSteps         int
	MaxVerifyRetries int
	Verifier         AgentVerifier
	OnStep           func(rec tools.ToolExecutionRecord)
	History          []contracts.Message // Optional existing history when resuming after ask_user
}

// AgentLoopResult captures the full auditable execution trace and outcome of an agent loop.
type AgentLoopResult struct {
	AgentID         string                           `json:"agent_id"`
	AgentName       string                           `json:"agent_name"`
	Status          AgentLoopStatus                  `json:"status"`
	Summary         string                           `json:"summary"`
	Steps           []tools.ToolExecutionRecord      `json:"steps"`
	FilesTouched    []string                         `json:"files_touched,omitempty"`
	Validations     []validators.ValidationEvidence  `json:"validations,omitempty"`
	PendingQuestion string                           `json:"pending_question,omitempty"`
	PendingOptions  []string                         `json:"pending_options,omitempty"`
	HandoffTarget   string                           `json:"handoff_target,omitempty"`
	HandoffReason   string                           `json:"handoff_reason,omitempty"`
	VerifyRetries   int                              `json:"verify_retries"`
	Error           string                           `json:"error,omitempty"`
	History         []contracts.Message              `json:"-"`
}

// RunAgentLoop executes a bounded, provider-agnostic ReAct / JSON-Action loop for a specialist agent.
func RunAgentLoop(ctx context.Context, cfg AgentLoopConfig) *AgentLoopResult {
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
		Steps:     []tools.ToolExecutionRecord{},
	}

	if cfg.Provider == nil {
		res.Error = "AIProvider is required for RunAgentLoop"
		return res
	}
	if cfg.Executor == nil {
		res.Error = "tools.Executor is required for RunAgentLoop"
		return res
	}
	if cfg.MaxSteps <= 0 {
		cfg.MaxSteps = 100
	}
	if cfg.MaxVerifyRetries <= 0 {
		cfg.MaxVerifyRetries = 2
	}

	allowedDefs := tools.AllowedToolsForRole(agentID)
	sysPrompt := buildAgentLoopSystemPrompt(cfg.Agent, allowedDefs)

	history := append([]contracts.Message{}, cfg.History...)
	if len(history) == 0 {
		initialUser := fmt.Sprintf("# Task Goal\n%s\n\n# Project & Environment Context\n%s\n\nBegin by inspecting what you need and respond with a single JSON action.", cfg.Goal, cfg.ContextMarkdown)
		history = append(history, contracts.Message{Role: "user", Content: initialUser})
	}

	touchedSet := make(map[string]bool)

	for step := 1; step <= cfg.MaxSteps; step++ {
		if ctx.Err() != nil {
			res.Error = ctx.Err().Error()
			res.History = history
			return res
		}

		resp, err := cfg.Provider.Chat(ctx, contracts.Prompt{
			SystemMessage: sysPrompt,
			UserMessage:   history[len(history)-1].Content,
			Messages:      history,
		})
		if err != nil {
			res.Error = fmt.Sprintf("provider error on step %d: %v", step, err)
			res.History = history
			return res
		}

		history = append(history, contracts.Message{Role: "assistant", Content: resp.Text})

		call, parseErr := parseToolCall(resp.Text)
		if parseErr != nil {
			// Feed a concise format-repair instruction back to the LLM without aborting immediately.
			history = append(history, contracts.Message{
				Role:    "user",
				Content: fmt.Sprintf("Invalid JSON action format (%v). Respond ONLY with a single JSON object: {\"thought\":\"...\",\"action\":\"<tool_name>\",\"params\":{...}}", parseErr),
			})
			continue
		}

		rec := cfg.Executor.Execute(ctx, step, agentID, call)
		res.Steps = append(res.Steps, rec)
		for _, f := range rec.FilesTouched {
			if !touchedSet[f] {
				touchedSet[f] = true
				res.FilesTouched = append(res.FilesTouched, f)
			}
		}
		if cfg.OnStep != nil {
			cfg.OnStep(rec)
		}

		// 1. Mid-flight clarification requested by the agent
		if rec.NeedsUserInput {
			res.Status = AgentStatusAwaitingUser
			res.PendingQuestion = rec.Question
			res.PendingOptions = rec.QuestionOpts
			res.Summary = rec.Summary
			res.History = history
			return res
		}

		// 2. ExecutionGuard requires human approval before running this action
		if rec.NeedsApproval {
			res.Status = AgentStatusAwaitingApproval
			res.Summary = rec.Output
			res.History = history
			return res
		}

		// 3. Agent explicitly hands off / returns work to another specialist
		if rec.HandoffTarget != "" {
			res.Status = AgentStatusHandedOff
			res.HandoffTarget = rec.HandoffTarget
			res.HandoffReason = rec.HandoffReason
			res.Summary = rec.Summary
			res.History = history
			return res
		}

		// 4. Agent declares completion -> run mandatory deterministic self-verification
		if rec.Completed {
			res.Summary = rec.Output
			if cfg.Verifier != nil {
				evs := cfg.Verifier(ctx, res)
				res.Validations = evs
				var failures []string
				for _, ev := range evs {
					if ev.Mandatory && ev.Status == validators.StatusFail {
						failures = append(failures, fmt.Sprintf("- [%s/%s] %s: %s", ev.ValidatorID, ev.ControlID, ev.ToolOrCommand, ev.Reason))
					}
				}
				if len(failures) > 0 {
					if res.VerifyRetries < cfg.MaxVerifyRetries {
						res.VerifyRetries++
						history = append(history, contracts.Message{
							Role: "user",
							Content: fmt.Sprintf(
								"Self-verification FAILED (retry %d/%d). You MUST fix these real errors before calling complete_task again:\n%s",
								res.VerifyRetries, cfg.MaxVerifyRetries, strings.Join(failures, "\n"),
							),
						})
						continue
					}
					res.Status = AgentStatusFailed
					res.Error = "self-verification failed after retries:\n" + strings.Join(failures, "\n")
					res.History = history
					return res
				}
			}
			res.Status = AgentStatusCompleted
			res.History = history
			return res
		}

		// 5. Normal tool observation -> append to history for the next turn
		obs := fmt.Sprintf("Tool `%s` result (guard=%s, success=%v, exit=%d):\n%s",
			rec.Tool, rec.GuardDecision, rec.Success, rec.ExitCode, rec.Output)
		history = append(history, contracts.Message{Role: "user", Content: obs})
	}

	res.Status = AgentStatusFailed
	res.Error = fmt.Sprintf("agent %s reached max_steps (%d) without completing task", agentID, cfg.MaxSteps)
	res.History = history
	return res
}

func buildAgentLoopSystemPrompt(agent *agents.AgentSpec, defs []tools.ToolDefinition) string {
	var b strings.Builder
	if agent != nil {
		b.WriteString(fmt.Sprintf("# Agent Identity: %s (%s)\n", agent.Name, agent.ID))
		if agent.Mission != "" {
			b.WriteString("Mission: " + agent.Mission + "\n")
		}
		if agent.Behavior != "" {
			b.WriteString("\n## Behavior & Rules\n" + agent.Behavior + "\n")
		}
		if agent.Skills != "" {
			b.WriteString("\n## Skills\n" + agent.Skills + "\n")
		}
		if agent.Checklist != "" {
			b.WriteString("\n## Verification Checklist\n" + agent.Checklist + "\n")
		}
	}
	b.WriteString("\n")
	b.WriteString(tools.FormatToolPrompt(defs))
	return b.String()
}

// parseToolCall extracts a single JSON ToolCall from raw LLM text, tolerating markdown code fences.
func parseToolCall(raw string) (tools.ToolCall, error) {
	trimmed := strings.TrimSpace(raw)
	// Strip ```json ... ``` fences if present
	if idx := strings.Index(trimmed, "```"); idx >= 0 {
		sub := trimmed[idx+3:]
		if nl := strings.Index(sub, "\n"); nl >= 0 {
			sub = sub[nl+1:]
		}
		if end := strings.Index(sub, "```"); end >= 0 {
			trimmed = strings.TrimSpace(sub[:end])
		}
	}
	// Extract first balanced JSON object if there is leading/trailing chatter
	start := strings.Index(trimmed, "{")
	end := strings.LastIndex(trimmed, "}")
	if start < 0 || end <= start {
		return tools.ToolCall{}, fmt.Errorf("no JSON object found in response")
	}
	candidate := trimmed[start : end+1]

	var call tools.ToolCall
	if err := json.Unmarshal([]byte(candidate), &call); err != nil {
		return tools.ToolCall{}, err
	}
	if strings.TrimSpace(call.Action) == "" {
		return tools.ToolCall{}, fmt.Errorf("missing required 'action' field")
	}
	return call, nil
}
