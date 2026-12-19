package llm

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// HTTP is an OpenAI-compatible chat endpoint: Gemini, OpenRouter, a local
// Ollama, or anything else that speaks the same protocol.
type HTTP struct {
	ProviderName string
	BaseURL      string // e.g. https://openrouter.ai/api/v1
	APIKey       string // empty means no Authorization header (local models)
	Model        string
	Timeout      time.Duration
	Client       *http.Client
}

func (h *HTTP) Name() string { return h.ProviderName }

func (h *HTTP) Ask(ctx context.Context, req Request) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, orDefault(h.Timeout, 60*time.Second))
	defer cancel()

	body, err := json.Marshal(map[string]any{
		"model":    h.Model,
		"messages": buildMessages(req),
	})
	if err != nil {
		return "", err
	}
	url := strings.TrimRight(h.BaseURL, "/") + "/chat/completions"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if h.APIKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+h.APIKey)
	}

	client := h.Client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return "", fmt.Errorf("HTTP %d: %s", resp.StatusCode, truncate(string(raw), 300))
	}
	return parseAnswer(raw)
}

type message struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

type part struct {
	Type     string    `json:"type"`
	Text     string    `json:"text,omitempty"`
	ImageURL *imageURL `json:"image_url,omitempty"`
}

type imageURL struct {
	URL string `json:"url"`
}

func buildMessages(req Request) []message {
	var user any = req.Text
	if len(req.Image) > 0 {
		parts := []part{}
		if strings.TrimSpace(req.Text) != "" {
			parts = append(parts, part{Type: "text", Text: req.Text})
		}
		url := "data:image/png;base64," + base64.StdEncoding.EncodeToString(req.Image)
		parts = append(parts, part{Type: "image_url", ImageURL: &imageURL{URL: url}})
		user = parts
	}
	msgs := []message{}
	if req.System != "" {
		msgs = append(msgs, message{Role: "system", Content: req.System})
	}
	return append(msgs, message{Role: "user", Content: user})
}

// parseAnswer pulls the text out of a chat completion response.
func parseAnswer(raw []byte) (string, error) {
	var out struct {
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Message      struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("unreadable response: %s", truncate(string(raw), 200))
	}
	if out.Error != nil {
		return "", fmt.Errorf("provider error: %s", truncate(out.Error.Message, 300))
	}
	if len(out.Choices) == 0 {
		return "", errors.New("response had no choices")
	}
	choice := out.Choices[0]

	text := contentText(choice.Message.Content)
	if strings.TrimSpace(text) == "" {
		if choice.FinishReason != "" {
			return "", fmt.Errorf("empty answer (finish reason: %s)", choice.FinishReason)
		}
		return "", errors.New("empty answer")
	}
	return strings.TrimSpace(text), nil
}

// contentText handles both content shapes: a plain string, or a list of parts.
func contentText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []struct {
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &parts) == nil {
		var b strings.Builder
		for i, p := range parts {
			if i > 0 {
				b.WriteString("\n")
			}
			b.WriteString(p.Text)
		}
		return b.String()
	}
	return ""
}

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
