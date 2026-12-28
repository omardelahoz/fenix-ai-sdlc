package brownfield

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"
)

// RepoContext summarizes an existing (brownfield) codebase for AI agents without exceeding token budgets.
type RepoContext struct {
	RootDir        string            `json:"root_dir"`
	IsBrownfield   bool              `json:"is_brownfield"`
	IsGitRepo      bool              `json:"is_git_repo"`
	Stacks         []string          `json:"stacks"`
	TotalFiles     int               `json:"total_files"`
	SampledFiles   []string          `json:"sampled_files"`
	ManifestSnips  map[string]string `json:"manifest_snippets,omitempty"`
}

var ignoredDirs = map[string]bool{
	".git": true, "node_modules": true, "vendor": true, "dist": true, "build": true,
	"bin": true, "obj": true, "target": true, ".next": true, ".nuxt": true,
	"__pycache__": true, ".venv": true, "venv": true, "_fenix": true, ".fenix": true,
}

var manifestFiles = map[string]bool{
	"go.mod": true, "package.json": true, "pyproject.toml": true, "requirements.txt": true,
	"pom.xml": true, "build.gradle": true, "pubspec.yaml": true, "dockerfile": true,
}

// ScanRepository inspects rootDir to determine whether it is an existing brownfield codebase,
// detects its technology stacks, collects a bounded file tree, and reads key manifest files.
func ScanRepository(rootDir string) (*RepoContext, error) {
	absRoot, err := filepath.Abs(filepath.Clean(rootDir))
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(absRoot)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("repository directory not found: %s", absRoot)
	}

	ctx := &RepoContext{
		RootDir:       absRoot,
		ManifestSnips: make(map[string]string),
	}

	if _, err := os.Stat(filepath.Join(absRoot, ".git")); err == nil {
		ctx.IsGitRepo = true
	}

	stackSet := make(map[string]bool)
	const maxSampledFiles = 120
	const maxManifestBytes = 2400

	_ = filepath.WalkDir(absRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if path != absRoot && ignoredDirs[strings.ToLower(name)] {
				return filepath.SkipDir
			}
			return nil
		}

		rel, err := filepath.Rel(absRoot, path)
		if err != nil {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		lowerName := strings.ToLower(name)
		ext := strings.ToLower(filepath.Ext(name))

		// Ignore Fénix DSL specs when deciding if an existing source codebase exists
		if ext != ".fdl" && ext != ".wdl" && ext != ".pmf" {
			ctx.TotalFiles++
		}

		switch {
		case lowerName == "go.mod" || ext == ".go":
			stackSet["Go"] = true
		case lowerName == "package.json" || ext == ".ts" || ext == ".tsx" || ext == ".js" || ext == ".jsx":
			stackSet["Node/JS/TS"] = true
		case ext == ".csproj" || ext == ".sln" || ext == ".cs" || ext == ".xaml":
			stackSet[".NET/C#/XAML"] = true
		case lowerName == "pyproject.toml" || lowerName == "requirements.txt" || ext == ".py":
			stackSet["Python"] = true
		case lowerName == "pom.xml" || lowerName == "build.gradle" || ext == ".java":
			stackSet["Java"] = true
		case lowerName == "pubspec.yaml" || ext == ".dart":
			stackSet["Flutter/Dart"] = true
		case lowerName == "dockerfile":
			stackSet["Docker"] = true
		}

		if len(ctx.SampledFiles) < maxSampledFiles {
			ctx.SampledFiles = append(ctx.SampledFiles, relSlash)
		}

		if (manifestFiles[lowerName] || ext == ".csproj") && len(ctx.ManifestSnips) < 6 {
			if raw, rErr := os.ReadFile(path); rErr == nil {
				snip := strings.TrimSpace(strings.ToValidUTF8(string(raw), "\uFFFD"))
				if len(snip) > maxManifestBytes {
					cut := maxManifestBytes
					for cut > 0 && !utf8.RuneStart(snip[cut]) {
						cut--
					}
					snip = snip[:cut] + "\n... (truncated)"
				}
				ctx.ManifestSnips[relSlash] = snip
			}
		}
		return nil
	})

	for st := range stackSet {
		ctx.Stacks = append(ctx.Stacks, st)
	}
	sort.Strings(ctx.Stacks)
	sort.Strings(ctx.SampledFiles)

	// Consider brownfield if recognized source/manifest stacks exist in the directory.
	ctx.IsBrownfield = len(ctx.Stacks) > 0
	return ctx, nil
}

// PromptSummary formats the scanned brownfield repository context into a concise Markdown block
// ready to be injected into AI agent prompts.
func (r *RepoContext) PromptSummary() string {
	if r == nil || !r.IsBrownfield {
		return ""
	}
	var b strings.Builder
	b.WriteString("## Existing Repository Context (Brownfield Codebase)\n")
	fmt.Fprintf(&b, "- **Detected Stacks:** %s\n", strings.Join(r.Stacks, ", "))
	fmt.Fprintf(&b, "- **Git Repository:** %v | **Indexed Files:** %d\n", r.IsGitRepo, r.TotalFiles)
	b.WriteString("- **Rule:** Respect existing architecture, folder layout, naming conventions, and dependencies. Produce minimal, scoped changes rather than rewriting unrelated files.\n\n")

	if len(r.SampledFiles) > 0 {
		b.WriteString("### File Tree (Sample)\n```\n")
		for _, f := range r.SampledFiles {
			b.WriteString(f + "\n")
		}
		b.WriteString("```\n")
	}

	if len(r.ManifestSnips) > 0 {
		keys := make([]string, 0, len(r.ManifestSnips))
		for k := range r.ManifestSnips {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		b.WriteString("\n### Key Project Manifests\n")
		for _, k := range keys {
			fmt.Fprintf(&b, "\n#### `%s`\n```\n%s\n```\n", k, r.ManifestSnips[k])
		}
	}
	return strings.TrimSpace(b.String())
}
