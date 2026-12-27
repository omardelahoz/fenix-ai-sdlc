package ui

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/contracts"
)

type e2eScriptedProvider struct {
	replies []string
	idx     int
}

func (p *e2eScriptedProvider) Chat(_ context.Context, _ contracts.Prompt) (contracts.Response, error) {
	if p.idx >= len(p.replies) {
		return contracts.Response{Text: `{"thought":"done","action":"complete_task","params":{"summary":"step finished"}}`}, nil
	}
	r := p.replies[p.idx]
	p.idx++
	return contracts.Response{Text: r}, nil
}

func (p *e2eScriptedProvider) Stream(_ context.Context, _ contracts.Prompt) (<-chan string, error) {
	ch := make(chan string, 1)
	close(ch)
	return ch, nil
}
func (p *e2eScriptedProvider) ProviderName() string      { return "e2e-mock" }
func (p *e2eScriptedProvider) AvailableModels() []string { return []string{"mock"} }

func waitNotRunning(t *testing.T, srv *Server) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		srv.mu.RLock()
		r := srv.running
		srv.mu.RUnlock()
		if !r {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for server execution to pause or finish")
}

// TestE2E_MissingReferencedFile_PausesPersistsAcrossRestartAndResumes verifies:
// 1. User submits a request referencing a non-existent file -> deterministic AwaitingUser pause listing real files.
// 2. Server restarts -> pending question & plan survive 100% intact from disk (orchestrator-plan.json).
// 3. User answers via /api/orchestrate/resume -> agent writes real file, tool_log persists to tool-log.json.
func TestE2E_MissingReferencedFile_PausesPersistsAcrossRestartAndResumes(t *testing.T) {
	projDir := t.TempDir()
	agentsDir := filepath.Join("..", "..", "..", "fenix-system", "agents")
	artDir := filepath.Join(projDir, "_fenix", "artifacts")

	// Seed an actual spec file with a different name than what the user types
	_ = os.WriteFile(filepath.Join(projDir, "MochilaApp-Spec.md"), []byte("# Real Spec\nBackend: .NET 8\n"), 0o644)

	prov := &e2eScriptedProvider{
		replies: []string{
			`{"thought":"read real spec","action":"read_file","params":{"path":"MochilaApp-Spec.md"}}`,
			`{"thought":"write discovery doc","action":"write_file","params":{"path":"docs/discovery.md","content":"# Discovery\nVerified spec"}}`,
			`{"thought":"done","action":"complete_task","params":{"summary":"Discovery completed using MochilaApp-Spec.md"}}`,
		},
	}
	resolver := func(_, _ string) (contracts.AIProvider, error) { return prov, nil }

	srv1 := NewServer(projDir, agentsDir, artDir, resolver)
	ts1 := httptest.NewServer(srv1.Handler())

	// 1. Trigger orchestrate referencing missing file "MochilaApp-FENIX.md"
	body := bytes.NewBufferString(`{"title":"Iniciar MochilaApp","description":"Usa el archivo MochilaApp-FENIX.md"}`)
	resp, err := http.Post(ts1.URL+"/api/orchestrate", "application/json", body)
	if err != nil {
		t.Fatalf("POST /api/orchestrate failed: %v", err)
	}
	var initData map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&initData)
	resp.Body.Close()
	if initData["status"] != "awaiting_user" {
		t.Fatalf("expected awaiting_user for missing file, got %+v", initData)
	}

	// 2. Simulate full server restart (close srv1, create brand-new srv2 pointing to same projDir/artDir)
	ts1.Close()
	_ = srv1.Close()

	srv2 := NewServer(projDir, agentsDir, artDir, resolver)
	defer srv2.Close()
	ts2 := httptest.NewServer(srv2.Handler())
	defer ts2.Close()

	stResp, err := http.Get(ts2.URL + "/api/status")
	if err != nil {
		t.Fatalf("GET /api/status after restart failed: %v", err)
	}
	var stData struct {
		OrchestratorPlan struct {
			Status string `json:"status"`
			Steps  []struct {
				Status     string `json:"status"`
				LoopResult struct {
					PendingQuestion string   `json:"pending_question"`
					PendingOptions  []string `json:"pending_options"`
				} `json:"loop_result"`
			} `json:"steps"`
		} `json:"orchestrator_plan"`
	}
	_ = json.NewDecoder(stResp.Body).Decode(&stData)
	stResp.Body.Close()

	if stData.OrchestratorPlan.Status != "AwaitingUser" {
		t.Fatalf("expected AwaitingUser to survive server restart, got %q", stData.OrchestratorPlan.Status)
	}
	q := stData.OrchestratorPlan.Steps[0].LoopResult.PendingQuestion
	if !strings.Contains(q, "MochilaApp-FENIX.md") || !strings.Contains(q, "MochilaApp-Spec.md") {
		t.Errorf("expected persisted question to list missing & real files, got %q", q)
	}

	// 3. Answer the question -> resumes and executes tools
	resResp, err := http.Post(ts2.URL+"/api/orchestrate/resume", "application/json", bytes.NewBufferString(`{"answer":"Usa MochilaApp-Spec.md"}`))
	if err != nil || resResp.StatusCode != http.StatusAccepted {
		t.Fatalf("POST /api/orchestrate/resume failed: err=%v resp=%v", err, resResp)
	}
	resResp.Body.Close()
	waitNotRunning(t, srv2)

	// Verify real file written by agent and tool-log.json persisted on disk
	if _, err := os.Stat(filepath.Join(projDir, "docs", "discovery.md")); err != nil {
		t.Errorf("expected agent to write docs/discovery.md on disk: %v", err)
	}
	if _, err := os.Stat(filepath.Join(artDir, "tool-log.json")); err != nil {
		t.Errorf("expected tool-log.json to be persisted on disk: %v", err)
	}
}

// TestE2E_BrownfieldBugfix_SkipsDiscoveryAndPatchesExistingFile verifies Brownfield flow end-to-end.
func TestE2E_BrownfieldBugfix_SkipsDiscoveryAndPatchesExistingFile(t *testing.T) {
	projDir := t.TempDir()
	agentsDir := filepath.Join("..", "..", "..", "fenix-system", "agents")
	artDir := filepath.Join(projDir, "_fenix", "artifacts")

	_ = os.WriteFile(filepath.Join(projDir, "package.json"), []byte(`{"name":"shop","dependencies":{"react":"18.2.0"}}`), 0o644)
	_ = os.MkdirAll(filepath.Join(projDir, "src"), 0o755)
	_ = os.WriteFile(filepath.Join(projDir, "src", "checkout.ts"), []byte("export const charge = () => { submit(); submit(); };"), 0o644)

	prov := &e2eScriptedProvider{
		replies: []string{
			// Step 0: Analysis
			`{"thought":"read checkout","action":"read_file","params":{"path":"src/checkout.ts"}}`,
			`{"thought":"found double submit","action":"complete_task","params":{"summary":"Found duplicate submit() call"}}`,
			// Step 1: Implementation
			`{"thought":"patch checkout","action":"patch_file","params":{"path":"src/checkout.ts","target":"submit(); submit();","replacement":"submit();"}}`,
			`{"thought":"patched","action":"complete_task","params":{"summary":"Removed duplicate submit()"}}`,
		},
	}
	resolver := func(_, _ string) (contracts.AIProvider, error) { return prov, nil }

	srv := NewServer(projDir, agentsDir, artDir, resolver)
	defer srv.Close()
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	resp, err := http.Post(ts.URL+"/api/orchestrate", "application/json", bytes.NewBufferString(`{"request_type":"bug","title":"Corregir doble cobro","description":"Se cobra dos veces en checkout"}`))
	if err != nil || resp.StatusCode != http.StatusAccepted {
		t.Fatalf("POST /api/orchestrate brownfield failed: err=%v resp=%v", err, resp)
	}
	var out struct {
		Plan struct {
			IsBrownfield bool `json:"is_brownfield"`
			Steps        []struct {
				StageName string `json:"stage_name"`
			} `json:"steps"`
		} `json:"plan"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	resp.Body.Close()

	if !out.Plan.IsBrownfield {
		t.Fatalf("expected IsBrownfield=true")
	}
	for _, s := range out.Plan.Steps {
		if s.StageName == "Discovery" {
			t.Errorf("brownfield bugfix should skip Discovery")
		}
	}

	waitNotRunning(t, srv)
	patched, _ := os.ReadFile(filepath.Join(projDir, "src", "checkout.ts"))
	if strings.Contains(string(patched), "submit(); submit();") {
		t.Errorf("expected src/checkout.ts to be patched, got: %s", string(patched))
	}
}
