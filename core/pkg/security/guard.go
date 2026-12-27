package security

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Decision is the deterministic outcome of ExecutionGuard.Evaluate (ADR-0022).
type Decision string

const (
	DecisionAllow Decision = "ALLOW"
	DecisionAsk   Decision = "ASK"
	DecisionDeny  Decision = "DENY"
)

// ActionKind classifies an operation requested during SDLC execution.
type ActionKind string

const (
	ActionReadFile   ActionKind = "read_file"
	ActionWriteFile  ActionKind = "write_file"
	ActionDeleteFile ActionKind = "delete_file"
	ActionRunCommand ActionKind = "run_command"
	ActionGitOp      ActionKind = "git_op"
	ActionBoardOp    ActionKind = "board_op"
)

// ActionRequest describes an operation to be checked before execution.
type ActionRequest struct {
	Kind        ActionKind `json:"kind"`
	TargetPath  string     `json:"target_path,omitempty"`
	Command     string     `json:"command,omitempty"`
	Args        []string   `json:"args,omitempty"`
	GitOp       string     `json:"git_op,omitempty"`      // clone, branch, add, commit, push, create-pr
	GitBranch   string     `json:"git_branch,omitempty"`  // e.g. fenix/feat-001
	BoardAction string     `json:"board_action,omitempty"`
}

// GuardDecision captures the security verdict and human-readable rationale.
type GuardDecision struct {
	Decision Decision `json:"decision"`
	Reason   string   `json:"reason"`
	RuleID   string   `json:"rule_id"`
}

// ExecutionGuard enforces the 3-tier permission model confined to a ProjectRoot.
type ExecutionGuard struct {
	projectRoot string
}

// NewExecutionGuard creates a guard confined to projectRoot.
func NewExecutionGuard(projectRoot string) (*ExecutionGuard, error) {
	if strings.TrimSpace(projectRoot) == "" {
		return nil, fmt.Errorf("project root is required for ExecutionGuard")
	}
	abs, err := filepath.Abs(filepath.Clean(projectRoot))
	if err != nil {
		return nil, fmt.Errorf("invalid project root %q: %w", projectRoot, err)
	}
	return &ExecutionGuard{projectRoot: abs}, nil
}

// Evaluate inspects req and returns ALLOW, ASK, or DENY.
func (g *ExecutionGuard) Evaluate(req ActionRequest) GuardDecision {
	// 1. Validate path confinement whenever TargetPath is provided.
	if strings.TrimSpace(req.TargetPath) != "" {
		if deny := g.checkPathConfinement(req.TargetPath); deny != nil {
			return *deny
		}
	}

	switch req.Kind {
	case ActionReadFile:
		return GuardDecision{Decision: DecisionAllow, RuleID: "SEC-READ-PROJECT", Reason: "read within active project root"}

	case ActionWriteFile:
		return GuardDecision{Decision: DecisionAllow, RuleID: "SEC-WRITE-PROJECT", Reason: "write within active project root"}

	case ActionDeleteFile:
		// Outside-project deletion was already blocked by checkPathConfinement above.
		// Inside-project deletion ALWAYS requires explicit human authorization.
		return GuardDecision{
			Decision: DecisionAsk,
			RuleID:   "SEC-DELETE-ASK",
			Reason:   fmt.Sprintf("deleting %q inside project requires explicit human approval", req.TargetPath),
		}

	case ActionRunCommand:
		return g.evaluateCommand(req.Command, req.Args)

	case ActionGitOp:
		return g.evaluateGit(req.GitOp, req.GitBranch, req.Args)

	case ActionBoardOp:
		return GuardDecision{
			Decision: DecisionAllow,
			RuleID:   "SEC-BOARD-ALLOW",
			Reason:   fmt.Sprintf("board/backlog operation %q is permitted", req.BoardAction),
		}

	default:
		return GuardDecision{
			Decision: DecisionAsk,
			RuleID:   "SEC-UNKNOWN-ASK",
			Reason:   fmt.Sprintf("unknown action kind %q requires human authorization", req.Kind),
		}
	}
}

func (g *ExecutionGuard) checkPathConfinement(target string) *GuardDecision {
	lower := strings.ToLower(filepath.ToSlash(target))
	for _, sensitive := range []string{"/.ssh", "/.aws", "/.kube", "/.gnupg", "\\.ssh", "\\.aws"} {
		if strings.Contains(lower, sensitive) {
			return &GuardDecision{
				Decision: DecisionDeny,
				RuleID:   "SEC-DENY-CREDENTIALS",
				Reason:   fmt.Sprintf("access to sensitive credential path %q is permanently blocked", target),
			}
		}
	}

	resolved := target
	if !filepath.IsAbs(resolved) {
		resolved = filepath.Join(g.projectRoot, resolved)
	}
	absTarget, err := filepath.Abs(filepath.Clean(resolved))
	if err != nil {
		return &GuardDecision{
			Decision: DecisionDeny,
			RuleID:   "SEC-DENY-INVALID-PATH",
			Reason:   fmt.Sprintf("invalid path %q: %v", target, err),
		}
	}

	rel, err := filepath.Rel(g.projectRoot, absTarget)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return &GuardDecision{
			Decision: DecisionDeny,
			RuleID:   "SEC-DENY-OUTSIDE-PROJECT",
			Reason:   fmt.Sprintf("path %q escapes active project root %q", target, g.projectRoot),
		}
	}

	// Block symlinks that may escape the project root.
	if info, statErr := os.Lstat(absTarget); statErr == nil && info.Mode()&os.ModeSymlink != 0 {
		return &GuardDecision{
			Decision: DecisionDeny,
			RuleID:   "SEC-DENY-SYMLINK",
			Reason:   fmt.Sprintf("symlink %q is not allowed", target),
		}
	}
	return nil
}

func (g *ExecutionGuard) evaluateCommand(binary string, args []string) GuardDecision {
	baseBin := strings.ToLower(strings.TrimSuffix(filepath.Base(strings.TrimSpace(binary)), ".exe"))
	fullCmd := strings.ToLower(strings.TrimSpace(baseBin + " " + strings.Join(args, " ")))

	// Tier 1: Hard-deny destructive commands
	destructive := []string{
		"rm -rf", "rm -fr", "del /s", "rmdir /s", "format ", "diskpart",
		"remove-item", "drop database", "drop table", "--force", "reset --hard",
	}
	for _, pat := range destructive {
		if strings.Contains(fullCmd, pat) {
			return GuardDecision{
				Decision: DecisionDeny,
				RuleID:   "SEC-DENY-DESTRUCTIVE-CMD",
				Reason:   fmt.Sprintf("destructive command pattern %q is permanently blocked", pat),
			}
		}
	}

	// Tier 3: Safe allow-listed read / build / test commands
	sub := ""
	if len(args) > 0 {
		sub = strings.ToLower(strings.TrimSpace(args[0]))
	}
	switch baseBin {
	case "go":
		if sub == "test" || sub == "build" || sub == "vet" || sub == "version" || sub == "list" {
			return GuardDecision{Decision: DecisionAllow, RuleID: "SEC-ALLOW-GO-BUILD", Reason: "allow-listed Go build/test command"}
		}
		if sub == "get" || sub == "install" {
			return GuardDecision{Decision: DecisionAsk, RuleID: "SEC-ASK-DEPENDENCY", Reason: "installing Go dependencies requires human authorization"}
		}
	case "npm", "pnpm", "yarn":
		if sub == "test" || (sub == "run" && len(args) > 1 && (args[1] == "build" || args[1] == "test" || args[1] == "lint")) {
			return GuardDecision{Decision: DecisionAllow, RuleID: "SEC-ALLOW-JS-BUILD", Reason: "allow-listed JS build/test command"}
		}
		if sub == "install" || sub == "add" || sub == "i" {
			return GuardDecision{Decision: DecisionAsk, RuleID: "SEC-ASK-DEPENDENCY", Reason: "installing JS packages requires human authorization"}
		}
	case "dotnet":
		if sub == "build" || sub == "test" || sub == "--info" {
			return GuardDecision{Decision: DecisionAllow, RuleID: "SEC-ALLOW-DOTNET-BUILD", Reason: "allow-listed .NET build/test command"}
		}
		if sub == "add" {
			return GuardDecision{Decision: DecisionAsk, RuleID: "SEC-ASK-DEPENDENCY", Reason: "adding .NET packages requires human authorization"}
		}
	case "pytest":
		return GuardDecision{Decision: DecisionAllow, RuleID: "SEC-ALLOW-PYTEST", Reason: "allow-listed Python test runner"}
	case "git":
		return g.evaluateGit(sub, "", args)
	}

	// Tier 2: Any other shell/PowerShell command requires explicit human approval
	return GuardDecision{
		Decision: DecisionAsk,
		RuleID:   "SEC-ASK-SHELL-CMD",
		Reason:   fmt.Sprintf("command %q is outside the automatic allow-list and requires human approval", fullCmd),
	}
}

func (g *ExecutionGuard) evaluateGit(op, branch string, args []string) GuardDecision {
	op = strings.ToLower(strings.TrimSpace(op))
	joined := strings.ToLower(strings.Join(args, " "))
	if strings.Contains(joined, "--force") || strings.Contains(joined, " -f") {
		return GuardDecision{Decision: DecisionDeny, RuleID: "SEC-DENY-GIT-FORCE", Reason: "force git operations are permanently blocked"}
	}

	switch op {
	case "status", "diff", "log", "branch", "rev-parse", "clone", "add", "commit", "checkout", "create-pr":
		return GuardDecision{Decision: DecisionAllow, RuleID: "SEC-ALLOW-GIT-SAFE", Reason: fmt.Sprintf("safe project git operation %q is permitted", op)}
	case "push":
		b := strings.ToLower(strings.TrimSpace(branch))
		if b == "main" || b == "master" || strings.Contains(joined, " main") || strings.Contains(joined, " master") {
			return GuardDecision{Decision: DecisionDeny, RuleID: "SEC-DENY-PUSH-MAIN", Reason: "direct push to protected main/master branch is permanently blocked"}
		}
		return GuardDecision{Decision: DecisionAllow, RuleID: "SEC-ALLOW-GIT-PUSH-FEATURE", Reason: "push to non-main feature branch is permitted"}
	default:
		return GuardDecision{Decision: DecisionAsk, RuleID: "SEC-ASK-GIT-OP", Reason: fmt.Sprintf("git operation %q requires human authorization", op)}
	}
}
