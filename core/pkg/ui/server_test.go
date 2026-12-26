package ui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestUIServer_StatusHTMLAndGenerate(t *testing.T) {
	examplesDir := filepath.Join("..", "..", "..", "fenix-examples")
	agentsDir := filepath.Join("..", "..", "..", "fenix-system", "agents")
	artDir := t.TempDir()

	srv := NewServer(examplesDir, agentsDir, artDir, nil)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. Root serves embedded Mission Control HTML
	resp, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatalf("GET / failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET / status = %d, want 200", resp.StatusCode)
	}

	// 2. /api/status returns workspace, providers, and agents
	statusResp, err := http.Get(ts.URL + "/api/status")
	if err != nil {
		t.Fatalf("GET /api/status failed: %v", err)
	}
	defer statusResp.Body.Close()
	var payload map[string]any
	if err := json.NewDecoder(statusResp.Body).Decode(&payload); err != nil {
		t.Fatalf("decode /api/status failed: %v", err)
	}
	if payload["workspace"] == nil || payload["providers"] == nil {
		t.Errorf("expected workspace and providers in /api/status, got %+v", payload)
	}

	// 3. POST /api/generate (preview mode) succeeds and writes code-bundle-ir.json
	genBody := bytes.NewBufferString(`{"provider":"dry-run","apply":false}`)
	genResp, err := http.Post(ts.URL+"/api/generate", "application/json", genBody)
	if err != nil {
		t.Fatalf("POST /api/generate failed: %v", err)
	}
	defer genResp.Body.Close()
	if genResp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/generate status = %d, want 200", genResp.StatusCode)
	}

	// 4. GET /api/artifact?name=code-bundle-ir.json reads back the generated artifact
	artResp, err := http.Get(ts.URL + "/api/artifact?name=code-bundle-ir.json")
	if err != nil {
		t.Fatalf("GET /api/artifact failed: %v", err)
	}
	defer artResp.Body.Close()
	var artData map[string]string
	_ = json.NewDecoder(artResp.Body).Decode(&artData)
	if !strings.Contains(artData["content"], "CodeBundleIR") {
		t.Errorf("expected CodeBundleIR in artifact content, got %q", artData["content"])
	}
}
