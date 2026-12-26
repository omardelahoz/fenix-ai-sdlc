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

// GeminiAdapter implements contracts.AIProvider for Google's Gemini API.
type GeminiAdapter struct {
	config *contracts.GeminiConfig
	client *http.Client
}

// NewGeminiAdapter creates a new Gemini adapter.
func NewGeminiAdapter(config *contracts.GeminiConfig) *GeminiAdapter {
	cfg := *config
	if cfg.BaseURL == "" {
		cfg.BaseURL = "https://generativelanguage.googleapis.com"
	}
	cfg.BaseURL = strings.TrimRight(cfg.BaseURL, "/")
	if cfg.Model == "" {
		cfg.Model = "gemini-2.5-flash"
	}

	timeout := time.Duration(cfg.Timeout) * time.Second
	if timeout == 0 {
		timeout = 60 * time.Second
	}

	return &GeminiAdapter{
		config: &cfg,
		client: &http.Client{Timeout: timeout},
	}
}

// Chat sends a prompt to Gemini's generateContent API and returns the response.
func (a *GeminiAdapter) Chat(ctx context.Context, prompt contracts.Prompt) (contracts.Response, error) {
	body := a.buildRequestBody(prompt)

	jsonBody, err := json.Marshal(body)
	if err != nil {
		return contracts.Response{}, fmt.Errorf("failed to marshal Gemini request: %w", err)
	}

	url := fmt.Sprintf("%s/v1beta/models/%s:generateContent", a.config.BaseURL, a.config.Model)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewBuffer(jsonBody))
	if err != nil {
		return contracts.Response{}, fmt.Errorf("failed to create Gemini request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", a.config.APIKey)

	resp, err := a.client.Do(req)
	if err != nil {
		return contracts.Response{}, fmt.Errorf("failed to send Gemini request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		errBody, _ := io.ReadAll(resp.Body)
		return contracts.Response{}, fmt.Errorf("Gemini API error (status %d): %s", resp.StatusCode, string(errBody))
	}

	var parsed geminiGenerateResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return contracts.Response{}, fmt.Errorf("failed to decode Gemini response: %w", err)
	}

	text, finishReason := parsed.extractText()
	return contracts.Response{
		Text:         text,
		FinishReason: finishReason,
		TokenCount:   parsed.UsageMetadata.TotalTokenCount,
		Model:        a.config.Model,
		Metadata: map[string]interface{}{
			"prompt_tokens":     parsed.UsageMetadata.PromptTokenCount,
			"candidates_tokens": parsed.UsageMetadata.CandidatesTokenCount,
		},
	}, nil
}

// Stream sends a streaming generateContent request using SSE (`alt=sse`).
func (a *GeminiAdapter) Stream(ctx context.Context, prompt contracts.Prompt) (<-chan string, error) {
	ch := make(chan string, 100)
	body := a.buildRequestBody(prompt)

	jsonBody, err := json.Marshal(body)
	if err != nil {
		close(ch)
		return ch, fmt.Errorf("failed to marshal Gemini stream request: %w", err)
	}

	url := fmt.Sprintf("%s/v1beta/models/%s:streamGenerateContent?alt=sse", a.config.BaseURL, a.config.Model)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewBuffer(jsonBody))
	if err != nil {
		close(ch)
		return ch, fmt.Errorf("failed to create Gemini stream request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", a.config.APIKey)
	req.Header.Set("Accept", "text/event-stream")

	resp, err := a.client.Do(req)
	if err != nil {
		close(ch)
		return ch, fmt.Errorf("failed to send Gemini stream request: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		errBody, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		close(ch)
		return ch, fmt.Errorf("Gemini API error (status %d): %s", resp.StatusCode, string(errBody))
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
			if data == "" || data == "[DONE]" {
				continue
			}

			var chunk geminiGenerateResponse
			if err := json.Unmarshal([]byte(data), &chunk); err != nil {
				continue
			}
			text, _ := chunk.extractText()
			if text != "" {
				ch <- text
			}
		}
	}()

	return ch, nil
}

func (a *GeminiAdapter) ProviderName() string { return "gemini" }

func (a *GeminiAdapter) AvailableModels() []string {
	return []string{
		"gemini-2.5-pro",
		"gemini-2.5-flash",
		"gemini-2.0-flash",
	}
}

func (a *GeminiAdapter) buildRequestBody(prompt contracts.Prompt) map[string]interface{} {
	contents := make([]map[string]interface{}, 0, len(prompt.Messages)+1)
	for _, msg := range prompt.Messages {
		role := msg.Role
		if role == "assistant" {
			role = "model"
		}
		contents = append(contents, map[string]interface{}{
			"role":  role,
			"parts": []map[string]string{{"text": msg.Content}},
		})
	}
	if prompt.UserMessage != "" {
		contents = append(contents, map[string]interface{}{
			"role":  "user",
			"parts": []map[string]string{{"text": prompt.UserMessage}},
		})
	}

	body := map[string]interface{}{
		"contents": contents,
	}

	if prompt.SystemMessage != "" {
		body["systemInstruction"] = map[string]interface{}{
			"parts": []map[string]string{{"text": prompt.SystemMessage}},
		}
	}

	genCfg := map[string]interface{}{}
	if a.config.MaxTokens > 0 {
		genCfg["maxOutputTokens"] = a.config.MaxTokens
	}
	if a.config.Temperature > 0 {
		genCfg["temperature"] = a.config.Temperature
	}
	if len(genCfg) > 0 {
		body["generationConfig"] = genCfg
	}

	return body
}

type geminiGenerateResponse struct {
	Candidates []struct {
		Content struct {
			Parts []struct {
				Text string `json:"text"`
			} `json:"parts"`
		} `json:"content"`
		FinishReason string `json:"finishReason"`
	} `json:"candidates"`
	UsageMetadata struct {
		PromptTokenCount     int `json:"promptTokenCount"`
		CandidatesTokenCount int `json:"candidatesTokenCount"`
		TotalTokenCount      int `json:"totalTokenCount"`
	} `json:"usageMetadata"`
}

func (r *geminiGenerateResponse) extractText() (string, string) {
	if len(r.Candidates) == 0 {
		return "", "stop"
	}
	var b strings.Builder
	for _, part := range r.Candidates[0].Content.Parts {
		b.WriteString(part.Text)
	}
	finish := r.Candidates[0].FinishReason
	if finish == "" {
		finish = "stop"
	}
	return b.String(), finish
}
