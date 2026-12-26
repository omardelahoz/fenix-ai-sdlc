package lsp

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"
)

func TestLSPServer_InitializeDiagnosticsCompletionHover(t *testing.T) {
	clientIn, serverOut := io.Pipe()
	serverIn, clientOut := io.Pipe()

	srv := NewServer(serverIn, serverOut)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() {
		done <- srv.Run(ctx)
	}()

	reader := bufio.NewReader(clientIn)
	send := func(msg map[string]any) {
		t.Helper()
		if err := WriteMessage(clientOut, msg); err != nil {
			t.Fatalf("WriteMessage failed: %v", err)
		}
	}
	recv := func() *RPCMessage {
		t.Helper()
		m, err := ReadMessage(reader)
		if err != nil {
			t.Fatalf("ReadMessage failed: %v", err)
		}
		return m
	}

	// 1. Initialize handshake
	send(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{}})
	initResp := recv()
	if initResp.Result == nil {
		t.Fatal("expected initialize result")
	}

	// 2. Open broken FDL -> must publish syntax diagnostic
	send(map[string]any{
		"jsonrpc": "2.0",
		"method":  "textDocument/didOpen",
		"params": map[string]any{
			"textDocument": map[string]any{
				"uri":  "file:///workspace/broken.fdl",
				"text": "product Broken\n\nstory OrphanStory\n",
			},
		},
	})
	diagNotif := recv()
	if diagNotif.Method != "textDocument/publishDiagnostics" {
		t.Fatalf("expected publishDiagnostics, got %q", diagNotif.Method)
	}
	var diagParams PublishDiagnosticsParams
	if err := json.Unmarshal(diagNotif.Params, &diagParams); err != nil {
		t.Fatalf("unmarshal diagnostics: %v", err)
	}
	if len(diagParams.Diagnostics) == 0 {
		t.Fatal("expected at least 1 diagnostic for misplaced story")
	}

	// 3. Fix document via didChange -> diagnostics must clear
	send(map[string]any{
		"jsonrpc": "2.0",
		"method":  "textDocument/didChange",
		"params": map[string]any{
			"textDocument": map[string]any{"uri": "file:///workspace/broken.fdl"},
			"contentChanges": []map[string]any{{
				"text": "product Fixed\n\nfeature Auth\n    story Login\n        requirement\n            User can sign in\n",
			}},
		},
	})
	clearNotif := recv()
	var cleared PublishDiagnosticsParams
	_ = json.Unmarshal(clearNotif.Params, &cleared)
	if len(cleared.Diagnostics) != 0 {
		t.Fatalf("expected 0 diagnostics after fix, got %+v", cleared.Diagnostics)
	}

	// 4. Completion on FDL
	send(map[string]any{
		"jsonrpc": "2.0",
		"id":      2,
		"method":  "textDocument/completion",
		"params": map[string]any{
			"textDocument": map[string]any{"uri": "file:///workspace/broken.fdl"},
			"position":     map[string]any{"line": 0, "character": 0},
		},
	})
	compResp := recv()
	rawItems, _ := json.Marshal(compResp.Result)
	if !strings.Contains(string(rawItems), `"feature"`) || !strings.Contains(string(rawItems), `"requirement"`) {
		t.Errorf("expected FDL keyword completions, got %s", string(rawItems))
	}

	// 5. Hover on "product"
	send(map[string]any{
		"jsonrpc": "2.0",
		"id":      3,
		"method":  "textDocument/hover",
		"params": map[string]any{
			"textDocument": map[string]any{"uri": "file:///workspace/broken.fdl"},
			"position":     map[string]any{"line": 0, "character": 2},
		},
	})
	hoverResp := recv()
	rawHover, _ := json.Marshal(hoverResp.Result)
	if !strings.Contains(string(rawHover), "EngineeringIR") {
		t.Errorf("expected hover docs for product, got %s", string(rawHover))
	}

	// 6. Shutdown & exit
	send(map[string]any{"jsonrpc": "2.0", "id": 4, "method": "shutdown"})
	_ = recv()
	send(map[string]any{"jsonrpc": "2.0", "method": "exit"})
	clientOut.Close()
	clientIn.Close()

	if err := <-done; err != nil {
		t.Fatalf("server exited with error: %v", err)
	}
}
