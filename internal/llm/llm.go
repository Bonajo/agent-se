// Package llm is a minimal multi-provider chat client (Anthropic + OpenAI)
// with a per-session token budget. It uses plain net/http to keep the
// dependency tree small.
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Message is one turn in the conversation.
type Message struct {
	Role    string `json:"role"` // "user" or "assistant"
	Content string `json:"content"`
}

// Budget tracks approximate token usage for a session. Tokens are
// estimated as chars/4, which is good enough for a hard cost guardrail.
type Budget struct {
	Cap   int
	Used  int
}

// EstimateTokens approximates token count from text length.
func EstimateTokens(s string) int {
	n := len(s) / 4
	if n < 1 {
		n = 1
	}
	return n
}

// Add records usage and returns true if the cap is now exceeded.
func (b *Budget) Add(input, output string) bool {
	b.Used += EstimateTokens(input) + EstimateTokens(output)
	return b.Used > b.Cap
}

// Remaining returns estimated tokens left, never negative.
func (b *Budget) Remaining() int {
	if b.Cap-b.Used < 0 {
		return 0
	}
	return b.Cap - b.Used
}

// Client talks to one provider.
type Client struct {
	Provider string // "anthropic" or "openai"
	Model    string
	APIKey   string
	HTTP     *http.Client
	Budget   *Budget
}

// New builds a client with a default HTTP client.
func New(provider, model, apiKey string, budget *Budget) *Client {
	return &Client{
		Provider: provider,
		Model:    model,
		APIKey:   apiKey,
		HTTP:     &http.Client{Timeout: 120 * time.Second},
		Budget:   budget,
	}
}

// Provider endpoint URLs.
const (
	anthropicURL = "https://api.anthropic.com/v1/messages"
	openaiURL    = "https://api.openai.com/v1/chat/completions"
	mistralURL   = "https://api.mistral.ai/v1/chat/completions"
)

// Supported reports whether the provider is implemented.
func Supported(provider string) bool {
	switch provider {
	case "anthropic", "openai", "mistral":
		return true
	}
	return false
}

// sanitize drops empty-content messages, which providers reject (400).
func sanitize(history []Message) []Message {
	out := make([]Message, 0, len(history))
	for _, m := range history {
		if strings.TrimSpace(m.Content) != "" {
			out = append(out, m)
		}
	}
	return out
}

// Chat sends system + history and returns the assistant reply.
func (c *Client) Chat(ctx context.Context, system string, history []Message) (string, error) {
	if c.Budget != nil && c.Budget.Remaining() < 500 {
		return "", fmt.Errorf("token budget exhausted (%d/%d used) — end the session or start a new one", c.Budget.Used, c.Budget.Cap)
	}
	history = sanitize(history)
	switch c.Provider {
	case "anthropic":
		return c.chatAnthropic(ctx, system, history)
	case "openai":
		return c.chatCompletions(ctx, openaiURL, system, history)
	case "mistral":
		// Mistral's La Plateforme API is OpenAI-compatible.
		return c.chatCompletions(ctx, mistralURL, system, history)
	default:
		return "", fmt.Errorf("unsupported provider %q", c.Provider)
	}
}

func (c *Client) post(ctx context.Context, url string, headers map[string]string, body any) ([]byte, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	out, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("provider returned %s: %s", resp.Status, truncate(string(out), 300))
	}
	return out, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

// --- Anthropic Messages API ---

type anthropicRequest struct {
	Model     string    `json:"model"`
	MaxTokens int       `json:"max_tokens"`
	System    string    `json:"system,omitempty"`
	Messages  []Message `json:"messages"`
}

type anthropicResponse struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	Usage struct {
		InputTokens  int `json:"input_tokens"`
		OutputTokens int `json:"output_tokens"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func (c *Client) chatAnthropic(ctx context.Context, system string, history []Message) (string, error) {
	msgs := make([]Message, 0, len(history))
	for _, m := range history {
		if m.Role == "system" {
			continue
		}
		msgs = append(msgs, m)
	}
	body := anthropicRequest{Model: c.Model, MaxTokens: 1024, System: system, Messages: msgs}
	raw, err := c.post(ctx, anthropicURL, map[string]string{
		"x-api-key":         c.APIKey,
		"anthropic-version": "2023-06-01",
	}, body)
	if err != nil {
		return "", err
	}
	var resp anthropicResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return "", err
	}
	if resp.Error != nil {
		return "", fmt.Errorf("anthropic error: %s", resp.Error.Message)
	}
	var out string
	for _, b := range resp.Content {
		if b.Type == "text" {
			out += b.Text
		}
	}
	if c.Budget != nil {
		c.Budget.Used += resp.Usage.InputTokens + resp.Usage.OutputTokens
	}
	return out, nil
}

// --- OpenAI-compatible Chat Completions API ---

type openaiMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type openaiRequest struct {
	Model    string          `json:"model"`
	Messages []openaiMessage `json:"messages"`
	MaxTokens int            `json:"max_tokens"`
}

type openaiResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// chatCompletions talks to any OpenAI-compatible chat completions endpoint
// (OpenAI, Mistral, and others) at the given URL.
func (c *Client) chatCompletions(ctx context.Context, url, system string, history []Message) (string, error) {
	msgs := make([]openaiMessage, 0, len(history)+1)
	if system != "" {
		msgs = append(msgs, openaiMessage{Role: "system", Content: system})
	}
	for _, m := range history {
		msgs = append(msgs, openaiMessage{Role: m.Role, Content: m.Content})
	}
	body := openaiRequest{Model: c.Model, MaxTokens: 1024, Messages: msgs}
	raw, err := c.post(ctx, url, map[string]string{
		"Authorization": "Bearer " + c.APIKey,
	}, body)
	if err != nil {
		return "", err
	}
	var resp openaiResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return "", err
	}
	if resp.Error != nil {
		return "", fmt.Errorf("openai error: %s", resp.Error.Message)
	}
	if len(resp.Choices) == 0 {
		return "", fmt.Errorf("openai returned no choices")
	}
	if c.Budget != nil {
		c.Budget.Used += resp.Usage.PromptTokens + resp.Usage.CompletionTokens
	}
	return resp.Choices[0].Message.Content, nil
}
