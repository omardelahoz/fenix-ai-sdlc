package codegen

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/ir"
)

// BuildDeterministicGoScaffold generates a clean, compiling Go project scaffold
// directly from a normalized EngineeringIR (used by dry-run and offline verification).
func BuildDeterministicGoScaffold(engIR *ir.EngineeringIR) *CodeBundle {
	modSlug := toSlug(engIR.Product.Name)
	bundle := &CodeBundle{
		ProductName: engIR.Product.Name,
		Summary:     fmt.Sprintf("Deterministic Go scaffold for %s (%d features)", engIR.Product.Name, len(engIR.Features)),
	}

	// 1. go.mod
	bundle.Files = append(bundle.Files, GeneratedFile{
		Path:     "go.mod",
		Language: "go",
		Purpose:  "Go module definition",
		Content:  fmt.Sprintf("module example.com/%s\n\ngo 1.22\n", modSlug),
	})

	// 2. internal/domain/models.go
	var models strings.Builder
	models.WriteString("package domain\n\n")
	fmt.Fprintf(&models, "// ProductName is the canonical product compiled from FDL (%s).\n", engIR.Product.ID)
	fmt.Fprintf(&models, "const ProductName = %q\n\n", engIR.Product.Name)
	models.WriteString("// UserRole represents an actor defined in FDL.\n")
	models.WriteString("type UserRole string\n\n")
	if len(engIR.Product.Users) > 0 {
		models.WriteString("const (\n")
		for _, u := range engIR.Product.Users {
			fmt.Fprintf(&models, "\tRole%s UserRole = %q\n", toExportedIdent(u.Name), u.Name)
		}
		models.WriteString(")\n\n")
	}
	models.WriteString("// OperationResult is the standard result envelope for generated services.\n")
	models.WriteString("type OperationResult struct {\n")
	models.WriteString("\tFeature string `json:\"feature\"`\n")
	models.WriteString("\tStory   string `json:\"story\"`\n")
	models.WriteString("\tStatus  string `json:\"status\"`\n")
	models.WriteString("}\n")

	bundle.Files = append(bundle.Files, GeneratedFile{
		Path:     "internal/domain/models.go",
		Language: "go",
		Purpose:  "Core domain types and actor roles",
		Content:  models.String(),
	})

	// 3. One service + unit test file per FDL Feature
	var routeRegistrations strings.Builder
	for _, feat := range engIR.Features {
		featIdent := toExportedIdent(feat.Name)
		featFile := toSlug(feat.Name)

		var svc strings.Builder
		svc.WriteString("package service\n\n")
		fmt.Fprintf(&svc, "import \"example.com/%s/internal/domain\"\n\n", modSlug)
		fmt.Fprintf(&svc, "// %sService implements feature %s (%s).\n", featIdent, feat.Name, feat.ID)
		fmt.Fprintf(&svc, "type %sService struct{}\n\n", featIdent)
		fmt.Fprintf(&svc, "// New%sService constructs a new %sService.\n", featIdent, featIdent)
		fmt.Fprintf(&svc, "func New%sService() *%sService {\n\treturn &%sService{}\n}\n\n", featIdent, featIdent, featIdent)

		var testSrc strings.Builder
		testSrc.WriteString("package service\n\nimport \"testing\"\n\n")
		fmt.Fprintf(&testSrc, "func Test%sService(t *testing.T) {\n", featIdent)
		fmt.Fprintf(&testSrc, "\tsvc := New%sService()\n", featIdent)

		for _, story := range feat.Stories {
			storyIdent := toExportedIdent(story.Name)
			fmt.Fprintf(&svc, "// %s implements story %s (%s).\n", storyIdent, story.Name, story.ID)
			for _, req := range story.Requirements {
				fmt.Fprintf(&svc, "// Requirement (%s): %s\n", req.ID, req.Description)
			}
			fmt.Fprintf(&svc, "func (s *%sService) %s() domain.OperationResult {\n", featIdent, storyIdent)
			fmt.Fprintf(&svc, "\treturn domain.OperationResult{Feature: %q, Story: %q, Status: \"ok\"}\n", feat.Name, story.Name)
			svc.WriteString("}\n\n")

			fmt.Fprintf(&testSrc, "\tif res := svc.%s(); res.Status != \"ok\" {\n", storyIdent)
			fmt.Fprintf(&testSrc, "\t\tt.Fatalf(\"%s() status = %%q, want ok\", res.Status)\n\t}\n", storyIdent)

			routePath := fmt.Sprintf("/api/%s/%s", featFile, toSlug(story.Name))
			fmt.Fprintf(&routeRegistrations, "\tmux.HandleFunc(%q, func(w http.ResponseWriter, r *http.Request) {\n", routePath)
			fmt.Fprintf(&routeRegistrations, "\t\twriteJSON(w, service.New%sService().%s())\n\t})\n", featIdent, storyIdent)
		}
		testSrc.WriteString("}\n")

		bundle.Files = append(bundle.Files,
			GeneratedFile{
				Path:     fmt.Sprintf("internal/service/%s.go", featFile),
				Language: "go",
				Purpose:  fmt.Sprintf("Service implementation for feature %s", feat.Name),
				Content:  svc.String(),
			},
			GeneratedFile{
				Path:     fmt.Sprintf("internal/service/%s_test.go", featFile),
				Language: "go",
				Purpose:  fmt.Sprintf("Unit tests for feature %s", feat.Name),
				Content:  testSrc.String(),
			},
		)
	}

	// 4. cmd/server/main.go
	var mainGo strings.Builder
	mainGo.WriteString("package main\n\nimport (\n\t\"encoding/json\"\n\t\"log\"\n\t\"net/http\"\n")
	if len(engIR.Features) > 0 {
		fmt.Fprintf(&mainGo, "\n\t\"example.com/%s/internal/domain\"\n\t\"example.com/%s/internal/service\"\n", modSlug, modSlug)
	} else {
		fmt.Fprintf(&mainGo, "\n\t\"example.com/%s/internal/domain\"\n", modSlug)
	}
	mainGo.WriteString(")\n\nfunc main() {\n\tmux := http.NewServeMux()\n")
	mainGo.WriteString("\tmux.HandleFunc(\"/health\", func(w http.ResponseWriter, r *http.Request) {\n")
	mainGo.WriteString("\t\twriteJSON(w, map[string]string{\"product\": domain.ProductName, \"status\": \"healthy\"})\n\t})\n")
	mainGo.WriteString(routeRegistrations.String())
	mainGo.WriteString("\n\tlog.Printf(\"Starting %s HTTP server on :8080\", domain.ProductName)\n")
	mainGo.WriteString("\tlog.Fatal(http.ListenAndServe(\":8080\", mux))\n}\n\n")
	mainGo.WriteString("func writeJSON(w http.ResponseWriter, v any) {\n\tw.Header().Set(\"Content-Type\", \"application/json\")\n\t_ = json.NewEncoder(w).Encode(v)\n}\n")

	bundle.Files = append(bundle.Files, GeneratedFile{
		Path:     "cmd/server/main.go",
		Language: "go",
		Purpose:  "HTTP server entrypoint with feature routes",
		Content:  mainGo.String(),
	})

	// 5. README.md
	var readme strings.Builder
	fmt.Fprintf(&readme, "# %s\n\n", engIR.Product.Name)
	if engIR.Product.Vision != "" {
		fmt.Fprintf(&readme, "%s\n\n", engIR.Product.Vision)
	}
	readme.WriteString("Generated by **Fénix AI SDLC** from `EngineeringIR`.\n\n")
	readme.WriteString("## Run & Test\n\n```bash\ngo test ./...\ngo run ./cmd/server\n```\n")

	bundle.Files = append(bundle.Files, GeneratedFile{
		Path:     "README.md",
		Language: "markdown",
		Purpose:  "Generated project documentation",
		Content:  readme.String(),
	})

	return bundle
}

func toSlug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else if r == ' ' || r == '-' || r == '_' {
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "app"
	}
	return b.String()
}

func toExportedIdent(s string) string {
	var b strings.Builder
	capNext := true
	for _, r := range s {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			capNext = true
			continue
		}
		if capNext {
			b.WriteRune(unicode.ToUpper(r))
			capNext = false
		} else {
			b.WriteRune(r)
		}
	}
	out := b.String()
	if out == "" {
		return "Item"
	}
	if unicode.IsDigit(rune(out[0])) {
		return "N" + out
	}
	return out
}
