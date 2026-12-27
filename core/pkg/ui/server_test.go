package ui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestUIServer_StatusHTMLAndGenerate(t *testing.T) {
	examplesDir := filepath.Join("..", "..", "..", "fenix-examples")
	agentsDir := filepath.Join("..", "..", "..", "fenix-system", "agents")
	artDir := t.TempDir()

	srv := NewServer(examplesDir, agentsDir, artDir, nil)
	defer srv.Close()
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

func TestUIServer_RequestsConfigAndHistory(t *testing.T) {
	examplesDir := filepath.Join("..", "..", "..", "fenix-examples")
	agentsDir := filepath.Join("..", "..", "..", "fenix-system", "agents")
	artDir := filepath.Join(t.TempDir(), "artifacts")

	srv := NewServer(examplesDir, agentsDir, artDir, nil)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. Save config
	cfgResp, err := http.Post(ts.URL+"/api/config", "application/json", bytes.NewBufferString(`{"provider":"dry-run","auto_approve":true}`))
	if err != nil {
		t.Fatalf("POST /api/config failed: %v", err)
	}
	cfgResp.Body.Close()
	if cfgResp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/config status = %d, want 200", cfgResp.StatusCode)
	}

	// 2. Submit a vague natural-language requirement -> pauses in awaiting_clarification, then answers and starts
	reqBody := bytes.NewBufferString(`{"type":"auto","title":"Corregir error de doble cobro al cancelar","description":"Al cancelar se cobra dos veces","priority":"high"}`)
	reqResp, err := http.Post(ts.URL+"/api/requests", "application/json", reqBody)
	if err != nil {
		t.Fatalf("POST /api/requests failed: %v", err)
	}
	defer reqResp.Body.Close()
	if reqResp.StatusCode != http.StatusAccepted {
		t.Fatalf("POST /api/requests status = %d, want 202", reqResp.StatusCode)
	}
	var created map[string]any
	_ = json.NewDecoder(reqResp.Body).Decode(&created)
	if created["status"] != "awaiting_clarification" || created["clarification"] == nil {
		t.Errorf("expected awaiting_clarification for vague request, got %+v", created)
	}
	reqObj, _ := created["request"].(map[string]any)
	if reqObj["type"] != "bug" {
		t.Errorf("expected automatic inference to detect type=bug, got %v", reqObj["type"])
	}

	// Answer clarification -> starts pipeline
	ansResp, err := http.Post(ts.URL+"/api/clarifications/answer", "application/json", bytes.NewBufferString(`{"answers":{"Q-STACK":"Go + PostgreSQL","Q-PLATFORM":"Aplicación Web"}}`))
	if err != nil || ansResp.StatusCode != http.StatusAccepted {
		t.Fatalf("POST /api/clarifications/answer failed: err=%v resp=%v", err, ansResp)
	}
	ansResp.Body.Close()

	// 3. List requests & history endpoints respond 200
	listResp, err := http.Get(ts.URL + "/api/requests")
	if err != nil || listResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/requests failed: err=%v", err)
	}
	listResp.Body.Close()

	histResp, err := http.Get(ts.URL + "/api/history")
	if err != nil || histResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/history failed: err=%v", err)
	}
	histResp.Body.Close()

	// 4. Register a second project in another directory and switch to it
	otherDir := t.TempDir()
	regBody, _ := json.Marshal(map[string]any{"name": "Other Project", "root_path": otherDir, "create": true})
	regResp, err := http.Post(ts.URL+"/api/projects", "application/json", bytes.NewReader(regBody))
	if err != nil || regResp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /api/projects failed: err=%v status=%v", err, regResp)
	}
	regResp.Body.Close()

	projListResp, err := http.Get(ts.URL + "/api/projects")
	if err != nil || projListResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/projects failed: err=%v", err)
	}
	var projData struct {
		Projects []map[string]any `json:"projects"`
	}
	_ = json.NewDecoder(projListResp.Body).Decode(&projData)
	projListResp.Body.Close()
	if len(projData.Projects) < 2 {
		t.Errorf("expected at least 2 projects in SQLite registry, got %d", len(projData.Projects))
	}

	// Wait briefly for the async dry-run pipeline goroutine to finish before TempDir cleanup on Windows.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		srv.mu.RLock()
		stillRunning := srv.running
		srv.mu.RUnlock()
		if !stillRunning {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	_ = srv.Close()
}
