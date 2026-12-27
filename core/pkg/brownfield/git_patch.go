package brownfield

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/codegen"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/security"
)

// PatchOptions configures applying a generated CodeBundle safely onto an isolated Git branch
// inside an existing (brownfield) repository.
type PatchOptions struct {
	RepoDir    string
	BranchSlug string // e.g. "feat-001-cancel-booking" -> branch "fenix/feat-001-cancel-booking"
	Bundle     *codegen.CodeBundle
	Apply      bool // When false, computes preview only without touching branch or files
}

// PatchResult summarizes the isolated branch creation, applied file changes, and git diff stat.
type PatchResult struct {
	RepoDir      string               `json:"repo_dir"`
	BranchName   string               `json:"branch_name,omitempty"`
	UsedGit      bool                 `json:"used_git"`
	Applied      bool                 `json:"applied"`
	Changes      []codegen.FileChange `json:"changes"`
	DiffStat     string               `json:"diff_stat,omitempty"`
}

var reBranchSafe = regexp.MustCompile(`[^a-z0-9-]+`)

// ApplyChangesOnBranch applies bundle changes to an existing repository on a dedicated
// `fenix/<slug>` Git branch (never directly on main/master) and returns `git diff --stat`.
func ApplyChangesOnBranch(ctx context.Context, opts PatchOptions) (*PatchResult, error) {
	if opts.Bundle == nil {
		return nil, fmt.Errorf("code bundle is required")
	}
	absRepo, err := filepath.Abs(filepath.Clean(opts.RepoDir))
	if err != nil {
		return nil, err
	}

	slug := reBranchSafe.ReplaceAllString(strings.ToLower(strings.TrimSpace(opts.BranchSlug)), "-")
	slug = strings.Trim(slug, "-")
	if slug == "" {
		slug = "update"
	}
	branchName := "fenix/" + slug

	res := &PatchResult{
		RepoDir:    absRepo,
		BranchName: branchName,
		Applied:    opts.Apply,
	}

	// Validate every file path against ExecutionGuard confinement before touching disk.
	guard, err := security.NewExecutionGuard(absRepo)
	if err != nil {
		return nil, err
	}
	for _, f := range opts.Bundle.Files {
		verdict := guard.Evaluate(security.ActionRequest{
			Kind:       security.ActionWriteFile,
			TargetPath: f.Path,
		})
		if verdict.Decision != security.DecisionAllow {
			return nil, fmt.Errorf("ExecutionGuard blocked write to %q (%s): %s", f.Path, verdict.RuleID, verdict.Reason)
		}
	}

	// Preview mode: compute file changes without modifying git state or files on disk.
	if !opts.Apply {
		changes, err := codegen.WritePlan(absRepo, opts.Bundle)
		if err != nil {
			return nil, err
		}
		res.Changes = changes
		return res, nil
	}

	// If this is a Git repo and git is available, ensure we isolate edits on `fenix/<slug>`.
	if _, statErr := os.Stat(filepath.Join(absRepo, ".git")); statErr == nil {
		if gitBin, lookErr := exec.LookPath("git"); lookErr == nil {
			res.UsedGit = true
			if err := ensureIsolatedBranch(ctx, gitBin, absRepo, branchName); err != nil {
				return nil, fmt.Errorf("failed to prepare isolated git branch %q: %w", branchName, err)
			}
		}
	}

	changes, err := codegen.ApplyBundle(absRepo, opts.Bundle)
	if err != nil {
		return nil, err
	}
	res.Changes = changes

	if res.UsedGit {
		if gitBin, lookErr := exec.LookPath("git"); lookErr == nil {
			diffCmd := exec.CommandContext(ctx, gitBin, "status", "--short")
			diffCmd.Dir = absRepo
			if out, dErr := diffCmd.CombinedOutput(); dErr == nil {
				res.DiffStat = strings.TrimSpace(string(out))
			}
		}
	}

	return res, nil
}

func ensureIsolatedBranch(ctx context.Context, gitBin, repoDir, branchName string) error {
	// Check if branch already exists; if so checkout it, otherwise create from HEAD.
	chk := exec.CommandContext(ctx, gitBin, "rev-parse", "--verify", branchName)
	chk.Dir = repoDir
	if chk.Run() == nil {
		co := exec.CommandContext(ctx, gitBin, "checkout", branchName)
		co.Dir = repoDir
		if out, err := co.CombinedOutput(); err != nil {
			return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
		}
		return nil
	}

	create := exec.CommandContext(ctx, gitBin, "checkout", "-b", branchName)
	create.Dir = repoDir
	if out, err := create.CombinedOutput(); err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
