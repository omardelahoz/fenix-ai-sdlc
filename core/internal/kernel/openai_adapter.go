package kernel

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/contracts"
)

// OpenAIAdapter implements contracts.AIProvider for OpenAI (and OpenAI-compatible APIs).
type OpenAIAdapter struct {
	config *contracts.OpenAIConfig
	client *http.Client
}

// NewOpenAIAdapter creates a new OpenAI adapter.
func NewOpenAIAdapter(config *contracts.OpenAIConfig) *OpenAIAdapter {
	cfg := *config
	if cfg.BaseURL == "" {
		cfg.BaseURL = "https://api.openai.com"
	}
	cfg.BaseURL = strings.TrimRight(cfg.BaseURL, "/")
	if cfg.Model == "" {
		cfg.Model = "gpt-4o-mini"
	}

	timeout := time.Duration(cfg.Timeout) * time.Second
	if timeout == 0 {
		timeout = 60 * time.Second
	}

	return &OpenAIAdapter{
		config: &cfg,
		client: &http.Client{Timeout: timeout},
	}
}

// Chat sends a prompt to OpenAI's Chat Completions API and returns the response.
func (a *OpenAIAdapter) Chat(ctx context.Context, prompt contracts.Prompt) (contracts.Response, error) {
	body := map[string]interface{}{
		"model":    a.config.Model,
		"messages": buildOpenAIMessages(prompt),
	}
	if a.config.MaxTokens > 0 {
		body["max_tokens"] = a.config.MaxTokens
	}
	if a.config.Temperature > 0 {
		body["temperature"] = a.config.Temperature
	}

	jsonBody, err := json.Marshal(body)
	if err != nil {
		return contracts.Response{}, fmt.Errorf("failed to marshal OpenAI request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.config.BaseURL+"/v1/chat/completions", bytes.NewBuffer(jsonBody))
	if err != nil {
		return contracts.Response{}, fmt.Errorf("failed to create OpenAI request: %w", err)
	}
	a.setHeaders(req)

	resp, err := a.client.Do(req)
	if err != nil {
		return contracts.Response{}, fmt.Errorf("failed to send OpenAI request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		errBody, _ := io.ReadAll(resp.Body)
		return contracts.Response{}, fmt.Errorf("OpenAI API error (status %d): %s", resp.StatusCode, string(errBody))
	}

	var parsed struct {
		Model   string `json:"model"`
		Choices []struct {
			Message struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
			TotalTokens      int `json:"total_tokens"`
		} `json:"usage"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return contracts.Response{}, fmt.Errorf("failed to decode OpenAI response: %w", err)
	}

	text := ""
	finishReason := "stop"
	if len(parsed.Choices) > 0 {
		text = parsed.Choices[0].Message.Content
		if parsed.Choices[0].FinishReason != "" {
			finishReason = parsed.Choices[0].FinishReason
		}
	}

	return contracts.Response{
		Text:         text,
		FinishReason: finishReason,
		TokenCount:   parsed.Usage.TotalTokens,
		Model:        parsed.Model,
		Metadata: map[string]interface{}{
			"prompt_tokens":     parsed.Usage.PromptTokens,
			"completion_tokens": parsed.Usage.CompletionTokens,
		},
	}, nil
}

// Stream sends a streaming Chat Completions request and returns a channel of text chunks.
func (a *OpenAIAdapter) Stream(ctx context.Context, prompt contracts.Prompt) (<-chan string, error) {
	ch := make(chan string, 100)

	body := map[string]interface{}{
		"model":    a.config.Model,
		"stream":   true,
		"messages": buildOpenAIMessages(prompt),
	}
	if a.config.MaxTokens > 0 {
		body["max_tokens"] = a.config.MaxTokens
	}
	if a.config.Temperature > 0 {
		body["temperature"] = a.config.Temperature
	}

	jsonBody, err := json.Marshal(body)
	if err != nil {
		close(ch)
		return ch, fmt.Errorf("failed to marshal OpenAI stream request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.config.BaseURL+"/v1/chat/completions", bytes.NewBuffer(jsonBody))
	if err != nil {
		close(ch)
		return ch, fmt.Errorf("failed to create OpenAI stream request: %w", err)
	}
	a.setHeaders(req)
	req.Header.Set("Accept", "text/event-stream")

	resp, err := a.client.Do(req)
	if err != nil {
		close(ch)
		return ch, fmt.Errorf("failed to send OpenAI stream request: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		errBody, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		close(ch)
		return ch, fmt.Errorf("OpenAI API error (status %d): %s", resp.StatusCode, string(errBody))
	}

	go func() {
		defer close(ch)
		defer resp.Body.Close()

		scanner := bufio.NewScanner(resp.Body)
		for scanner.Scan() {
			line := scanner.Text()
			if !strings.HasPrefix(line, "data: ") {
				continue
			}
			data := strings.TrimSpace(strings.TrimPrefix(line, "data: "))
			if data == "[DONE]" {
				return
			}

			var chunk struct {
				Choices []struct {
					Delta struct {
						Content string `json:"content"`
					} `json:"delta"`
					FinishReason string `json:"finish_reason"`
				} `json:"choices"`
			}
			if err := json.Unmarshal([]byte(data), &chunk); err != nil {
				continue
			}
			if len(chunk.Choices) > 0 {
				if chunk.Choices[0].Delta.Content != "" {
					ch <- chunk.Choices[0].Delta.Content
				}
				if chunk.Choices[0].FinishReason != "" {
					return
				}
			}
		}
	}()

	return ch, nil
}

func (a *OpenAIAdapter) ProviderName() string { return "openai" }

func (a *OpenAIAdapter) AvailableModels() []string {
	return []string{
		"gpt-4o",
		"gpt-4o-mini",
		"o3-mini",
		"gpt-4.1",
	}
}

func (a *OpenAIAdapter) setHeaders(req *http.Request) {
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+a.config.APIKey)
	if a.config.Organization != "" {
		req.Header.Set("OpenAI-Organization", a.config.Organization)
	}
}

func buildOpenAIMessages(prompt contracts.Prompt) []map[string]string {
	messages := make([]map[string]string, 0, len(prompt.Messages)+2)
	if prompt.SystemMessage != "" {
		messages = append(messages, map[string]string{
			"role":    "system",
			"content": prompt.SystemMessage,
		})
	}
	for _, msg := range prompt.Messages {
		messages = append(messages, map[string]string{
			"role":    msg.Role,
			"content": msg.Content,
		})
	}
	if prompt.UserMessage != "" {
		messages = append(messages, map[string]string{
			"role":    "user",
			"content": prompt.UserMessage,
		})
	}
	return messages
}
