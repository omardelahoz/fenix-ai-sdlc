package envcheck

import (
	"os"
	"strings"
	"testing"
)

func TestParseRegQueryPath(t *testing.T) {
	raw := "\r\nHKEY_CURRENT_USER\\Environment\r\n    Path    REG_EXPAND_SZ    C:\\Tools\\flutter\\bin;C:\\Users\\demo\\.dotnet\\tools\r\n\r\n"
	got := parseRegQueryPath(raw)
	if !strings.Contains(got, `C:\Tools\flutter\bin`) || !strings.Contains(got, `.dotnet\tools`) {
		t.Fatalf("unexpected parsed path: %q", got)
	}
}

func TestMergePathEnv_AppendsMissingOnly(t *testing.T) {
	orig := os.Getenv("PATH")
	t.Cleanup(func() { _ = os.Setenv("PATH", orig) })

	_ = os.Setenv("PATH", `C:\Existing\Bin`)
	added := mergePathEnv(`C:\Existing\Bin\;C:\New\Flutter\bin`)
	if len(added) != 1 || added[0] != `C:\New\Flutter\bin` {
		t.Fatalf("expected only C:\\New\\Flutter\\bin added, got %+v", added)
	}
	if !strings.Contains(os.Getenv("PATH"), `C:\New\Flutter\bin`) {
		t.Fatalf("expected PATH to include newly added directory")
	}
}
