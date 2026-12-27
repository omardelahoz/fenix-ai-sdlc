package envcheck

import (
	"context"
	"strings"
	"testing"
)

func TestRunPreflightWithProbe_MissingPostgresAndDotnet(t *testing.T) {
	mockAvailable := map[string]string{
		"git":    "git version 2.45.0",
		"docker": "Docker version 26.1.0",
		"go":     "go version go1.22.5 windows/amd64",
	}
	probe := func(_ context.Context, binary string, _ []string) (string, string, bool) {
		if v, ok := mockAvailable[binary]; ok {
			return "/usr/bin/" + binary, v, true
		}
		return "", "", false
	}

	rep := RunPreflightWithProbe(context.Background(), []string{".NET 8", "PostgreSQL", "Flutter"}, probe)
	if !rep.HasBlockers {
		t.Fatalf("expected HasBlockers=true when dotnet, postgres, and flutter are missing")
	}
	if len(rep.Missing) != 3 {
		t.Fatalf("expected 3 missing requirements, got %d: %+v", len(rep.Missing), rep.Missing)
	}

	// Verify Docker suggestion appears for missing PostgreSQL since docker is available
	var foundDockerSug bool
	for _, m := range rep.Missing {
		if m.StackHint == "PostgreSQL" {
			for _, s := range m.Suggestions {
				if strings.Contains(strings.ToLower(s), "docker") {
					foundDockerSug = true
				}
			}
		}
	}
	if !foundDockerSug {
		t.Errorf("expected Docker suggestion for missing PostgreSQL when docker is installed")
	}

	md := rep.FormatMarkdown()
	if !strings.Contains(md, "PostgreSQL") || !strings.Contains(md, "Flutter") {
		t.Errorf("expected markdown summary to list missing requirements, got:\n%s", md)
	}
}

func TestRunPreflightWithProbe_AllSatisfied(t *testing.T) {
	mockAvailable := map[string]string{
		"node":   "v20.14.0",
		"npm":    "10.7.0",
		"python": "Python 3.12.2",
		"git":    "git version 2.45.0",
	}
	probe := func(_ context.Context, binary string, _ []string) (string, string, bool) {
		if v, ok := mockAvailable[binary]; ok {
			return "/usr/bin/" + binary, v, true
		}
		return "", "", false
	}

	rep := RunPreflightWithProbe(context.Background(), []string{"Node.js", "React", "Python FastAPI"}, probe)
	if rep.HasBlockers {
		t.Fatalf("expected HasBlockers=false, got missing: %+v", rep.Missing)
	}
	if len(rep.Missing) != 0 {
		t.Fatalf("expected 0 missing requirements, got %d", len(rep.Missing))
	}
}
