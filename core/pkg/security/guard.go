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

// PermissionPolicy defines project-configurable permission tiers for non-immutable actions.
// Immutable Tier-1 rules (outside-project confinement, destructive commands, push to main)
// cannot be weakened by PermissionPolicy.
type PermissionPolicy struct {
	DeleteInProject     Decision `json:"delete_in_project"`     // ASK (default) or DENY
	InstallDependencies Decision `json:"install_dependencies"`  // ALLOW, ASK (default), DENY
	GitPushAndPR        Decision `json:"git_push_and_pr"`       // ALLOW (default), ASK, DENY
	CustomShell         Decision `json:"custom_shell"`               // ALLOW, ASK (default) or DENY
	BoardOps            Decision `json:"board_ops"`                  // ALLOW (default), ASK, DENY
	AllowedCommands     []string `json:"allowed_commands,omitempty"` // User-approved "Allow Always" command prefixes
}

// DefaultPermissionPolicy returns Fénix's safe default permissions.
func DefaultPermissionPolicy() PermissionPolicy {
	return PermissionPolicy{
		DeleteInProject:     DecisionAsk,
		InstallDependencies: DecisionAsk,
		GitPushAndPR:        DecisionAllow,
		CustomShell:         DecisionAsk,
		BoardOps:            DecisionAllow,
	}
}

// ExecutionGuard enforces the 3-tier permission model confined to a ProjectRoot.
type ExecutionGuard struct {
	projectRoot string
	policy      PermissionPolicy
}

// NewExecutionGuard creates a guard confined to projectRoot with safe default permissions.
func NewExecutionGuard(projectRoot string) (*ExecutionGuard, error) {
	if strings.TrimSpace(projectRoot) == "" {
		return nil, fmt.Errorf("project root is required for ExecutionGuard")
	}
	abs, err := filepath.Abs(filepath.Clean(projectRoot))
	if err != nil {
		return nil, fmt.Errorf("invalid project root %q: %w", projectRoot, err)
	}
	return &ExecutionGuard{
		projectRoot: abs,
		policy:      DefaultPermissionPolicy(),
	}, nil
}

// WithPolicy applies project-level permission overrides while preserving immutable DENY rules.
func (g *ExecutionGuard) WithPolicy(p PermissionPolicy) *ExecutionGuard {
	def := DefaultPermissionPolicy()
	if isValidDecision(p.DeleteInProject) {
		def.DeleteInProject = p.DeleteInProject
	}
	if isValidDecision(p.InstallDependencies) {
		def.InstallDependencies = p.InstallDependencies
	}
	if isValidDecision(p.GitPushAndPR) {
		def.GitPushAndPR = p.GitPushAndPR
	}
	if isValidDecision(p.CustomShell) {
		def.CustomShell = p.CustomShell
	}
	if isValidDecision(p.BoardOps) {
		def.BoardOps = p.BoardOps
	}
	if len(p.AllowedCommands) > 0 {
		def.AllowedCommands = append([]string{}, p.AllowedCommands...)
	}
	g.policy = def
	return g
}

func isValidDecision(d Decision) bool {
	return d == DecisionAllow || d == DecisionAsk || d == DecisionDeny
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
		// Inside-project deletion follows project policy (ASK by default, or DENY).
		return GuardDecision{
			Decision: g.policy.DeleteInProject,
			RuleID:   "SEC-DELETE-PROJECT",
			Reason:   fmt.Sprintf("deleting %q inside project is configured as %s", req.TargetPath, g.policy.DeleteInProject),
		}

	case ActionRunCommand:
		return g.evaluateCommand(req.Command, req.Args)

	case ActionGitOp:
		return g.evaluateGit(req.GitOp, req.GitBranch, req.Args)

	case ActionBoardOp:
		return GuardDecision{
			Decision: g.policy.BoardOps,
			RuleID:   "SEC-BOARD-POLICY",
			Reason:   fmt.Sprintf("board/backlog operation %q is configured as %s", req.BoardAction, g.policy.BoardOps),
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
			return GuardDecision{Decision: g.policy.InstallDependencies, RuleID: "SEC-POLICY-DEPENDENCY", Reason: "Go dependency installation governed by project policy"}
		}
	case "npm", "pnpm", "yarn":
		if sub == "test" || (sub == "run" && len(args) > 1 && (args[1] == "build" || args[1] == "test" || args[1] == "lint")) {
			return GuardDecision{Decision: DecisionAllow, RuleID: "SEC-ALLOW-JS-BUILD", Reason: "allow-listed JS build/test command"}
		}
		if sub == "install" || sub == "add" || sub == "i" {
			return GuardDecision{Decision: g.policy.InstallDependencies, RuleID: "SEC-POLICY-DEPENDENCY", Reason: "JS dependency installation governed by project policy"}
		}
	case "dotnet":
		if sub == "build" || sub == "test" || sub == "--info" || sub == "--version" || sub == "restore" {
			return GuardDecision{Decision: DecisionAllow, RuleID: "SEC-ALLOW-DOTNET-BUILD", Reason: "allow-listed .NET build/test command"}
		}
		if sub == "add" {
			return GuardDecision{Decision: g.policy.InstallDependencies, RuleID: "SEC-POLICY-DEPENDENCY", Reason: ".NET package addition governed by project policy"}
		}
	case "flutter", "dart":
		if sub == "test" || sub == "analyze" || sub == "build" || sub == "doctor" || sub == "--version" {
			return GuardDecision{Decision: DecisionAllow, RuleID: "SEC-ALLOW-FLUTTER-BUILD", Reason: "allow-listed Flutter/Dart build/test command"}
		}
	case "az":
		if strings.Contains(fullCmd, " delete") || strings.Contains(fullCmd, " purge") || strings.Contains(fullCmd, " destroy") {
			return GuardDecision{Decision: DecisionAsk, RuleID: "SEC-ASK-AZ-DESTRUCTIVE", Reason: "destructive Azure CLI command requires explicit approval"}
		}
		if sub == "--version" || sub == "version" || sub == "account" || sub == "devops" || sub == "boards" || sub == "repos" {
			return GuardDecision{Decision: DecisionAllow, RuleID: "SEC-ALLOW-AZ-SAFE", Reason: "allow-listed Azure CLI / DevOps command"}
		}
	case "gh":
		if strings.Contains(fullCmd, " delete") {
			return GuardDecision{Decision: DecisionAsk, RuleID: "SEC-ASK-GH-DELETE", Reason: "destructive GitHub CLI command requires explicit approval"}
		}
		if sub == "--version" || sub == "auth" || sub == "repo" || sub == "pr" || sub == "issue" || sub == "status" {
			return GuardDecision{Decision: DecisionAllow, RuleID: "SEC-ALLOW-GH-SAFE", Reason: "allow-listed GitHub CLI command"}
		}
	case "pytest":
		return GuardDecision{Decision: DecisionAllow, RuleID: "SEC-ALLOW-PYTEST", Reason: "allow-listed Python test runner"}
	case "git":
		return g.evaluateGit(sub, "", args)
	}

	// Project-level "Allow Always" commands explicitly approved by the user
	for _, allowed := range g.policy.AllowedCommands {
		pat := strings.ToLower(strings.TrimSpace(allowed))
		if pat != "" && (baseBin == pat || fullCmd == pat || strings.HasPrefix(fullCmd, pat+" ")) {
			return GuardDecision{
				Decision: DecisionAllow,
				RuleID:   "SEC-ALLOW-USER-ALWAYS",
				Reason:   fmt.Sprintf("command %q is in project Allow-Always list (%q)", fullCmd, allowed),
			}
		}
	}

	// Tier 2: Any other shell/PowerShell command follows project policy (ASK or DENY)
	return GuardDecision{
		Decision: g.policy.CustomShell,
		RuleID:   "SEC-POLICY-SHELL-CMD",
		Reason:   fmt.Sprintf("command %q is outside the automatic allow-list (%s)", fullCmd, g.policy.CustomShell),
	}
}

func (g *ExecutionGuard) evaluateGit(op, branch string, args []string) GuardDecision {
	op = strings.ToLower(strings.TrimSpace(op))
	joined := strings.ToLower(strings.Join(args, " "))
	if strings.Contains(joined, "--force") || strings.Contains(joined, " -f") {
		return GuardDecision{Decision: DecisionDeny, RuleID: "SEC-DENY-GIT-FORCE", Reason: "force git operations are permanently blocked"}
	}

	switch op {
	case "status", "diff", "log", "branch", "rev-parse", "rev-list", "symbolic-ref",
		"clone", "init", "remote", "fetch", "pull", "merge", "config", "ls-remote",
		"ls-files", "show", "tag", "stash", "switch", "restore", "describe", "submodule",
		"add", "commit", "checkout":
		return GuardDecision{Decision: DecisionAllow, RuleID: "SEC-ALLOW-GIT-SAFE", Reason: fmt.Sprintf("safe project git operation %q is permitted", op)}
	case "create-pr":
		return GuardDecision{Decision: g.policy.GitPushAndPR, RuleID: "SEC-POLICY-GIT-PR", Reason: fmt.Sprintf("PR creation is configured as %s", g.policy.GitPushAndPR)}
	case "push":
		b := strings.ToLower(strings.TrimSpace(branch))
		if b == "main" || b == "master" || strings.Contains(joined, " main") || strings.Contains(joined, " master") {
			return GuardDecision{Decision: DecisionDeny, RuleID: "SEC-DENY-PUSH-MAIN", Reason: "direct push to protected main/master branch is permanently blocked"}
		}
		return GuardDecision{Decision: g.policy.GitPushAndPR, RuleID: "SEC-POLICY-GIT-PUSH", Reason: fmt.Sprintf("push to feature branch is configured as %s", g.policy.GitPushAndPR)}
	default:
		return GuardDecision{Decision: DecisionAsk, RuleID: "SEC-ASK-GIT-OP", Reason: fmt.Sprintf("git operation %q requires human authorization", op)}
	}
}
