package brownfield

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/codegen"
)

func TestScanRepository_DetectsBrownfieldStacksAndIgnoresNoise(t *testing.T) {
	tmp := t.TempDir()
	_ = os.WriteFile(filepath.Join(tmp, "go.mod"), []byte("module example.com/dh\n\ngo 1.22\n"), 0o644)
	_ = os.MkdirAll(filepath.Join(tmp, "internal", "api"), 0o755)
	_ = os.WriteFile(filepath.Join(tmp, "internal", "api", "handler.go"), []byte("package api\n"), 0o644)
	_ = os.MkdirAll(filepath.Join(tmp, "node_modules", "ignored"), 0o755)
	_ = os.WriteFile(filepath.Join(tmp, "node_modules", "ignored", "index.js"), []byte("x"), 0o644)

	ctx, err := ScanRepository(tmp)
	if err != nil {
		t.Fatalf("ScanRepository failed: %v", err)
	}
	if !ctx.IsBrownfield {
		t.Fatalf("expected IsBrownfield=true")
	}
	if len(ctx.Stacks) != 1 || ctx.Stacks[0] != "Go" {
		t.Fatalf("expected stacks=[Go], got %v", ctx.Stacks)
	}
	for _, f := range ctx.SampledFiles {
		if strings.Contains(f, "node_modules") {
			t.Errorf("node_modules should be ignored, found %s", f)
		}
	}
	summary := ctx.PromptSummary()
	if !strings.Contains(summary, "Brownfield Codebase") || !strings.Contains(summary, "example.com/dh") {
		t.Errorf("unexpected prompt summary: %s", summary)
	}
}

func TestApplyChangesOnBranch_IsolatesEditsFromMain(t *testing.T) {
	gitBin, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not in PATH")
	}
	tmp := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command(gitBin, args...)
		cmd.Dir = tmp
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v (%s)", args, err, string(out))
		}
	}

	runGit("init", "-b", "main")
	runGit("config", "user.email", "test@fenix.local")
	runGit("config", "user.name", "Fenix Test")
	_ = os.WriteFile(filepath.Join(tmp, "README.md"), []byte("# Existing Repo\n"), 0o644)
	runGit("add", ".")
	runGit("commit", "-m", "initial commit")

	bundle := &codegen.CodeBundle{
		ProductName: "ExistingRepo",
		Summary:     "Add health endpoint",
		Files: []codegen.GeneratedFile{
			{Path: "health.go", Language: "go", Content: "package main\n\nfunc Health() string { return \"ok\" }\n"},
		},
	}

	res, err := ApplyChangesOnBranch(context.Background(), PatchOptions{
		RepoDir:    tmp,
		BranchSlug: "FEAT-001 Add Health",
		Bundle:     bundle,
		Apply:      true,
	})
	if err != nil {
		t.Fatalf("ApplyChangesOnBranch failed: %v", err)
	}
	if !res.UsedGit || res.BranchName != "fenix/feat-001-add-health" {
		t.Fatalf("unexpected patch result: %+v", res)
	}
	if !strings.Contains(res.DiffStat, "health.go") {
		t.Errorf("expected health.go in DiffStat, got %q", res.DiffStat)
	}

	// Verify active branch is NOT main
	brOut, _ := exec.Command(gitBin, "-C", tmp, "branch", "--show-current").CombinedOutput()
	if strings.TrimSpace(string(brOut)) != "fenix/feat-001-add-health" {
		t.Errorf("expected current branch fenix/feat-001-add-health, got %q", string(brOut))
	}
}
