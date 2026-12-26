package kernel

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/contracts"
)

func TestOpenAIAdapter_ChatAndStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer test-openai-key" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if stream, _ := body["stream"].(bool); stream {
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"Hello "}}]}`)
			fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"OpenAI!"}}]}`)
			fmt.Fprintln(w, `data: [DONE]`)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"model":"gpt-4o-mini","choices":[{"message":{"role":"assistant","content":"OpenAI blueprint"},"finish_reason":"stop"}],"usage":{"prompt_tokens":10,"completion_tokens":20,"total_tokens":30}}`)
	}))
	defer srv.Close()

	adapter := NewOpenAIAdapter(&contracts.OpenAIConfig{
		ProviderConfig: contracts.ProviderConfig{
			APIKey:  "test-openai-key",
			BaseURL: srv.URL,
			Model:   "gpt-4o-mini",
		},
	})

	resp, err := adapter.Chat(context.Background(), contracts.Prompt{
		SystemMessage: "You are an architect.",
		UserMessage:   "Design TodoApp",
	})
	if err != nil {
		t.Fatalf("OpenAI Chat failed: %v", err)
	}
	if resp.Text != "OpenAI blueprint" || resp.TokenCount != 30 || resp.Model != "gpt-4o-mini" {
		t.Errorf("unexpected OpenAI Chat response: %+v", resp)
	}

	ch, err := adapter.Stream(context.Background(), contracts.Prompt{UserMessage: "hi"})
	if err != nil {
		t.Fatalf("OpenAI Stream failed: %v", err)
	}
	var streamed strings.Builder
	for chunk := range ch {
		streamed.WriteString(chunk)
	}
	if streamed.String() != "Hello OpenAI!" {
		t.Errorf("unexpected OpenAI Stream output: %q", streamed.String())
	}
}

func TestGeminiAdapter_ChatAndStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-goog-api-key") != "test-gemini-key" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		switch r.URL.Path {
		case "/v1beta/models/gemini-2.5-flash:generateContent":
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["systemInstruction"] == nil {
				http.Error(w, "missing systemInstruction", http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"candidates":[{"content":{"parts":[{"text":"Gemini blueprint"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":12,"candidatesTokenCount":18,"totalTokenCount":30}}`)
		case "/v1beta/models/gemini-2.5-flash:streamGenerateContent":
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprintln(w, `data: {"candidates":[{"content":{"parts":[{"text":"Hello "}]}}]}`)
			fmt.Fprintln(w, `data: {"candidates":[{"content":{"parts":[{"text":"Gemini!"}]}}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	adapter := NewGeminiAdapter(&contracts.GeminiConfig{
		ProviderConfig: contracts.ProviderConfig{
			APIKey:  "test-gemini-key",
			BaseURL: srv.URL,
			Model:   "gemini-2.5-flash",
		},
	})

	resp, err := adapter.Chat(context.Background(), contracts.Prompt{
		SystemMessage: "You are an architect.",
		UserMessage:   "Design BookingSystem",
	})
	if err != nil {
		t.Fatalf("Gemini Chat failed: %v", err)
	}
	if resp.Text != "Gemini blueprint" || resp.TokenCount != 30 {
		t.Errorf("unexpected Gemini Chat response: %+v", resp)
	}

	ch, err := adapter.Stream(context.Background(), contracts.Prompt{UserMessage: "hi"})
	if err != nil {
		t.Fatalf("Gemini Stream failed: %v", err)
	}
	var streamed strings.Builder
	for chunk := range ch {
		streamed.WriteString(chunk)
	}
	if streamed.String() != "Hello Gemini!" {
		t.Errorf("unexpected Gemini Stream output: %q", streamed.String())
	}
}

func TestClaudeAdapter_ChatAndStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/messages" || r.Header.Get("x-api-key") != "test-claude-key" {
			http.Error(w, "bad request", http.StatusUnauthorized)
			return
		}
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if stream, _ := body["stream"].(bool); stream {
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprintln(w, "event: content_block_delta")
			fmt.Fprintln(w, `data: {"type":"content_block_delta","delta":{"type":"text_delta","text":"Hello "}}`)
			fmt.Fprintln(w, `data: {"type":"content_block_delta","delta":{"type":"text_delta","text":"Claude!"}}`)
			fmt.Fprintln(w, `data: {"type":"message_stop"}`)
			return
		}
		if body["system"] != "Be concise" {
			http.Error(w, "expected top-level system field", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"model":"claude-3-5-sonnet-20241022","content":[{"type":"text","text":"Claude blueprint"}],"usage":{"input_tokens":8,"output_tokens":12}}`)
	}))
	defer srv.Close()

	adapter := NewClaudeAdapter(&contracts.ClaudeConfig{
		ProviderConfig: contracts.ProviderConfig{
			APIKey:    "test-claude-key",
			BaseURL:   srv.URL,
			Model:     "claude-3-5-sonnet-20241022",
			MaxTokens: 1024,
		},
	})

	resp, err := adapter.Chat(context.Background(), contracts.Prompt{
		SystemMessage: "Be concise",
		UserMessage:   "Design API",
	})
	if err != nil {
		t.Fatalf("Claude Chat failed: %v", err)
	}
	if resp.Text != "Claude blueprint" || resp.TokenCount != 20 {
		t.Errorf("unexpected Claude Chat response: %+v", resp)
	}

	ch, err := adapter.Stream(context.Background(), contracts.Prompt{UserMessage: "hi"})
	if err != nil {
		t.Fatalf("Claude Stream failed: %v", err)
	}
	var streamed strings.Builder
	for chunk := range ch {
		streamed.WriteString(chunk)
	}
	if streamed.String() != "Hello Claude!" {
		t.Errorf("unexpected Claude Stream output: %q", streamed.String())
	}
}

func TestOllamaAdapter_ChatStreamAndTags(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/tags":
			fmt.Fprint(w, `{"models":[{"name":"llama3.1:8b"},{"name":"codellama:13b"}]}`)
		case "/api/chat":
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if stream, _ := body["stream"].(bool); stream {
				fmt.Fprintln(w, `{"message":{"role":"assistant","content":"Hello "},"done":false}`)
				fmt.Fprintln(w, `{"message":{"role":"assistant","content":"Ollama!"},"done":true}`)
				return
			}
			fmt.Fprint(w, `{"model":"llama3.1:8b","message":{"role":"assistant","content":"Local blueprint"},"done_reason":"stop","total_eval_count":15}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	adapter := NewOllamaAdapter(&contracts.OllamaConfig{
		ProviderConfig: contracts.ProviderConfig{
			BaseURL: srv.URL,
			Model:   "llama3.1:8b",
		},
	})

	models := adapter.AvailableModels()
	if len(models) != 2 || models[0] != "llama3.1:8b" {
		t.Errorf("unexpected Ollama models: %v", models)
	}

	resp, err := adapter.Chat(context.Background(), contracts.Prompt{UserMessage: "hi"})
	if err != nil {
		t.Fatalf("Ollama Chat failed: %v", err)
	}
	if resp.Text != "Local blueprint" || resp.TokenCount != 15 {
		t.Errorf("unexpected Ollama Chat response: %+v", resp)
	}

	ch, err := adapter.Stream(context.Background(), contracts.Prompt{UserMessage: "hi"})
	if err != nil {
		t.Fatalf("Ollama Stream failed: %v", err)
	}
	var streamed strings.Builder
	for chunk := range ch {
		streamed.WriteString(chunk)
	}
	if streamed.String() != "Hello Ollama!" {
		t.Errorf("unexpected Ollama Stream output: %q", streamed.String())
	}
}

func TestProviderFactory_AllProviders(t *testing.T) {
	factory := NewProviderFactory()
	avail := factory.ListAvailableProviders()
	if len(avail) != 10 {
		t.Fatalf("expected 10 available providers, got %d (%v)", len(avail), avail)
	}

	cases := []struct {
		name string
		cfg  interface{}
	}{
		{"claude", &contracts.ClaudeConfig{}},
		{"antigravity", &contracts.AntigravityConfig{}},
		{"ollama", &contracts.OllamaConfig{}},
		{"openai", &contracts.OpenAIConfig{}},
		{"gemini", &contracts.GeminiConfig{}},
		{"antigravity-cli", &contracts.CLIBridgeConfig{}},
		{"codex-cli", &contracts.CLIBridgeConfig{}},
		{"claude-cli", &contracts.CLIBridgeConfig{}},
		{"gemini-cli", &contracts.CLIBridgeConfig{}},
		{"custom-cli", &contracts.CLIBridgeConfig{Name: "custom-cli", Binary: "my-cli"}},
	}

	for _, tc := range cases {
		p, err := factory.CreateProvider(tc.name, tc.cfg)
		if err != nil {
			t.Errorf("CreateProvider(%q) failed: %v", tc.name, err)
			continue
		}
		if p.ProviderName() != tc.name {
			t.Errorf("ProviderName() = %q, want %q", p.ProviderName(), tc.name)
		}
	}

	if _, err := factory.CreateProvider("unknown", nil); err == nil {
		t.Error("expected error for unknown provider")
	}
}
