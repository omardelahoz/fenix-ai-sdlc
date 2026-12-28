package validators

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/security"
)

// Semantic validation states per INTEGRATION.md §6.
const (
	StatusPass   = "PASS"
	StatusFail   = "FAIL"
	StatusNotRun = "NOT RUN"
	StatusNA     = "N/A"
)

// ValidationEvidence records an auditable, tool-backed verification outcome.
// Never populated from unverified LLM prose.
type ValidationEvidence struct {
	ValidatorID   string `json:"validator_id"`
	ControlID     string `json:"control_id"`
	PolicyID      string `json:"policy_id,omitempty"`
	PolicyVersion string `json:"policy_version,omitempty"`
	ToolOrCommand string `json:"tool_or_command"`
	Scope         string `json:"scope"`
	Status        string `json:"status"` // PASS, FAIL, NOT RUN, N/A
	Reason        string `json:"reason,omitempty"`
	ArtifactRef   string `json:"artifact_ref,omitempty"`
	Mandatory     bool   `json:"mandatory"`
}

// ValidationContext provides real filesystem/execution inputs to executable validators.
type ValidationContext struct {
	StageName         string
	AgentID           string
	DeliverablePath   string
	WorkDir           string
	CompileRequired   bool
	PolicyManifestSHA string
	ResolvedPolicies  int
}

// ValidatorRunner executes a real, deterministic check and returns structured evidence.
type ValidatorRunner interface {
	ID() string
	Run(ctx context.Context, vctx ValidationContext) ValidationEvidence
}

// EvaluateGateReadiness enforces orchestrator-controlled quality gates:
// any mandatory FAIL, NOT RUN, or unjustified N/A blocks progression.
func EvaluateGateReadiness(evidences []ValidationEvidence) error {
	var blockers []string
	for _, ev := range evidences {
		if !ev.Mandatory {
			continue
		}
		switch ev.Status {
		case StatusPass:
			continue
		case StatusNA:
			if strings.TrimSpace(ev.Reason) == "" {
				blockers = append(blockers, fmt.Sprintf("%s (%s): N/A requires an explicit reason", ev.ValidatorID, ev.ControlID))
			}
		case StatusFail:
			blockers = append(blockers, fmt.Sprintf("%s (%s): FAIL — %s", ev.ValidatorID, ev.ControlID, ev.Reason))
		case StatusNotRun:
			blockers = append(blockers, fmt.Sprintf("%s (%s): NOT RUN — %s", ev.ValidatorID, ev.ControlID, ev.Reason))
		default:
			blockers = append(blockers, fmt.Sprintf("%s (%s): invalid status %q", ev.ValidatorID, ev.ControlID, ev.Status))
		}
	}
	if len(blockers) > 0 {
		return fmt.Errorf("quality gate blocked: %s", strings.Join(blockers, "; "))
	}
	return nil
}

// DefaultStageValidators returns the standard executable validators for governed stages.
func DefaultStageValidators() []ValidatorRunner {
	return []ValidatorRunner{
		&PolicyResolutionValidator{},
		&DeliverableExistsValidator{},
		&SecretsScanValidator{},
	}
}

// PolicyResolutionValidator verifies that SHA-256 verified policies were resolved before execution.
type PolicyResolutionValidator struct{}

func (v *PolicyResolutionValidator) ID() string { return "PolicyResolutionValidator" }

func (v *PolicyResolutionValidator) Run(_ context.Context, vctx ValidationContext) ValidationEvidence {
	ev := ValidationEvidence{
		ValidatorID:   v.ID(),
		ControlID:     "QG-06",
		PolicyID:      "quality-gates",
		PolicyVersion: "1.0.0",
		ToolOrCommand: "fenix.policies.PolicyResolver",
		Scope:         vctx.AgentID,
		Mandatory:     true,
	}
	if vctx.AgentID == "" {
		ev.Status = StatusNA
		ev.Reason = "stage has no governed agent binding"
		return ev
	}
	if vctx.PolicyManifestSHA == "" || vctx.ResolvedPolicies == 0 {
		ev.Status = StatusNA
		ev.Reason = "agent is running without a governed policy-manifest binding (legacy/custom agent)"
		return ev
	}
	ev.Status = StatusPass
	ev.Reason = fmt.Sprintf("resolved %d SHA-256 verified policies (manifest %s)", vctx.ResolvedPolicies, vctx.PolicyManifestSHA[:minInt(12, len(vctx.PolicyManifestSHA))])
	return ev
}

// DeliverableExistsValidator verifies a real non-empty deliverable file was written on disk.
type DeliverableExistsValidator struct{}

func (v *DeliverableExistsValidator) ID() string { return "DeliverableExistsValidator" }

func (v *DeliverableExistsValidator) Run(_ context.Context, vctx ValidationContext) ValidationEvidence {
	ev := ValidationEvidence{
		ValidatorID:   v.ID(),
		ControlID:     "QG-01",
		PolicyID:      "quality-gates",
		PolicyVersion: "1.0.0",
		ToolOrCommand: "os.Stat(deliverable)",
		Scope:         vctx.StageName,
		ArtifactRef:   vctx.DeliverablePath,
		Mandatory:     true,
	}
	if vctx.DeliverablePath == "" {
		ev.Status = StatusNA
		ev.Reason = "no output directory configured for this execution"
		return ev
	}
	info, err := os.Stat(vctx.DeliverablePath)
	if err != nil {
		ev.Status = StatusFail
		ev.Reason = fmt.Sprintf("deliverable file missing: %v", err)
		return ev
	}
	if info.Size() == 0 {
		ev.Status = StatusFail
		ev.Reason = "deliverable file is empty (0 bytes)"
		return ev
	}
	ev.Status = StatusPass
	ev.Reason = fmt.Sprintf("verified deliverable on disk (%d bytes)", info.Size())
	return ev
}

// SecretsScanValidator scans generated artifacts for accidental hardcoded secrets/keys.
type SecretsScanValidator struct{}

var secretPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)-----BEGIN (RSA |EC |OPENSSH )?PRIVATE KEY-----`),
	regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`),
	regexp.MustCompile(`\bsk-[A-Za-z0-9]{24,}\b`),
	regexp.MustCompile(`(?i)\b(api_key|secret_key|password)\s*[:=]\s*["'][A-Za-z0-9_\-]{12,}["']`),
}

func (v *SecretsScanValidator) ID() string { return "SecretsScanValidator" }

func (v *SecretsScanValidator) Run(_ context.Context, vctx ValidationContext) ValidationEvidence {
	ev := ValidationEvidence{
		ValidatorID:   v.ID(),
		ControlID:     "SEC-02",
		PolicyID:      "application-security",
		PolicyVersion: "1.0.0",
		ToolOrCommand: "fenix.validators.SecretsScan",
		Scope:         vctx.StageName,
		ArtifactRef:   vctx.DeliverablePath,
		Mandatory:     true,
	}
	if vctx.DeliverablePath == "" {
		ev.Status = StatusNA
		ev.Reason = "no deliverable file on disk to scan"
		return ev
	}
	raw, err := os.ReadFile(vctx.DeliverablePath)
	if err != nil {
		ev.Status = StatusNotRun
		ev.Reason = fmt.Sprintf("could not read deliverable for secrets scan: %v", err)
		return ev
	}
	text := string(raw)
	for _, pat := range secretPatterns {
		if pat.MatchString(text) {
			ev.Status = StatusFail
			ev.Reason = "potential hardcoded secret or private key detected in deliverable"
			return ev
		}
	}
	ev.Status = StatusPass
	ev.Reason = "0 secret patterns matched"
	return ev
}

// CommandValidator runs an authorized external command (e.g. `go test ./...`) as real gate evidence.
type CommandValidator struct {
	Name      string
	ControlID string
	PolicyID  string
	Binary    string
	Args      []string
	Env       []string
	Mandatory bool
}

func (v *CommandValidator) ID() string { return v.Name }

func (v *CommandValidator) Run(ctx context.Context, vctx ValidationContext) ValidationEvidence {
	ev := ValidationEvidence{
		ValidatorID:   v.Name,
		ControlID:     v.ControlID,
		PolicyID:      v.PolicyID,
		ToolOrCommand: strings.TrimSpace(v.Binary + " " + strings.Join(v.Args, " ")),
		Scope:         vctx.WorkDir,
		Mandatory:     v.Mandatory,
	}
	if !vctx.CompileRequired {
		ev.Status = StatusNA
		ev.Reason = "stage agent declares compile=optional (non-code deliverable)"
		return ev
	}
	if vctx.WorkDir == "" {
		ev.Status = StatusNotRun
		ev.Reason = "no target repository working directory configured"
		return ev
	}
	if guard, gErr := security.NewExecutionGuard(vctx.WorkDir); gErr == nil {
		verdict := guard.Evaluate(security.ActionRequest{
			Kind:       security.ActionRunCommand,
			TargetPath: vctx.WorkDir,
			Command:    v.Binary,
			Args:       v.Args,
		})
		if verdict.Decision != security.DecisionAllow {
			ev.Status = StatusFail
			ev.Reason = fmt.Sprintf("ExecutionGuard blocked command (%s / %s): %s", verdict.Decision, verdict.RuleID, verdict.Reason)
			return ev
		}
	}
	cmd := exec.CommandContext(ctx, v.Binary, v.Args...)
	cmd.Dir = vctx.WorkDir
	if len(v.Env) > 0 {
		cmd.Env = append(os.Environ(), v.Env...)
	}
	out, err := cmd.CombinedOutput()
	trimmedOut := strings.TrimSpace(strings.ToValidUTF8(string(out), "\uFFFD"))
	if err != nil {
		msg := trimmedOut
		if len(msg) > 240 {
			cut := 240
			for cut > 0 && !utf8.RuneStart(msg[cut]) {
				cut--
			}
			msg = msg[:cut] + "..."
		}
		ev.Status = StatusFail
		ev.Reason = fmt.Sprintf("command exited with error: %v (%s)", err, msg)
		return ev
	}
	ev.Status = StatusPass
	if trimmedOut != "" {
		summary := strings.ReplaceAll(trimmedOut, "\r\n", " | ")
		summary = strings.ReplaceAll(summary, "\n", " | ")
		if len(summary) > 200 {
			cut := 200
			for cut > 0 && !utf8.RuneStart(summary[cut]) {
				cut--
			}
			summary = summary[:cut] + "..."
		}
		ev.Reason = summary
	} else {
		ev.Reason = "command exited with code 0"
	}
	return ev
}

// AutoTestSuiteValidator detects the generated project's toolchain (go.mod -> go test -cover ./...,
// package.json -> npm test) and executes real automated tests via CommandValidator.
type AutoTestSuiteValidator struct{}

func (v *AutoTestSuiteValidator) ID() string { return "AutoTestSuiteValidator" }

func (v *AutoTestSuiteValidator) Run(ctx context.Context, vctx ValidationContext) ValidationEvidence {
	base := ValidationEvidence{
		ValidatorID:   v.ID(),
		ControlID:     "TST-01",
		PolicyID:      "testing-standards",
		PolicyVersion: "1.0.0",
		Scope:         vctx.WorkDir,
		Mandatory:     true,
	}
	if vctx.WorkDir == "" {
		base.Status = StatusNA
		base.ToolOrCommand = "auto-detect"
		base.Reason = "no generated code directory available for this stage"
		return base
	}

	if _, err := os.Stat(vctx.WorkDir + string(os.PathSeparator) + "go.mod"); err == nil {
		goBin, lookErr := exec.LookPath("go")
		if lookErr != nil {
			base.Status = StatusNotRun
			base.ToolOrCommand = "go test -cover ./..."
			base.Reason = "go binary not found in PATH"
			return base
		}
		cmdVal := &CommandValidator{
			Name:      v.ID(),
			ControlID: "TST-01",
			PolicyID:  "testing-standards",
			Binary:    goBin,
			Args:      []string{"test", "-cover", "./..."},
			Env:       []string{"GOWORK=off"},
			Mandatory: true,
		}
		ev := cmdVal.Run(ctx, ValidationContext{
			StageName:       vctx.StageName,
			WorkDir:         vctx.WorkDir,
			CompileRequired: true,
		})
		ev.PolicyVersion = "1.0.0"
		ev.ToolOrCommand = "go test -cover ./..."
		return ev
	}

	if _, err := os.Stat(vctx.WorkDir + string(os.PathSeparator) + "package.json"); err == nil {
		npmBin, lookErr := exec.LookPath("npm")
		if lookErr != nil {
			base.Status = StatusNotRun
			base.ToolOrCommand = "npm test"
			base.Reason = "npm binary not found in PATH"
			return base
		}
		cmdVal := &CommandValidator{
			Name:      v.ID(),
			ControlID: "TST-01",
			PolicyID:  "testing-standards",
			Binary:    npmBin,
			Args:      []string{"test"},
			Mandatory: true,
		}
		ev := cmdVal.Run(ctx, ValidationContext{
			StageName:       vctx.StageName,
			WorkDir:         vctx.WorkDir,
			CompileRequired: true,
		})
		ev.PolicyVersion = "1.0.0"
		ev.ToolOrCommand = "npm test"
		return ev
	}

	base.Status = StatusNA
	base.ToolOrCommand = "auto-detect"
	base.Reason = "no recognized test manifest (go.mod or package.json) in generated directory"
	return base
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
