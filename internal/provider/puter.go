package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Puter implements the Puter AI driver API (api.puter.com/drivers/call).
// Puter proxies many upstream providers through a single driver endpoint
// with a "driver_name" parameter selecting the model.
type Puter struct {
	platform string
	modelID  string
	apiKey   string
	keyID    int64
	timeout  time.Duration
	http     *http.Client
	base     string
}

const puterBase = "https://api.puter.com"

func NewPuter(platform, modelID, apiKey string, timeout time.Duration) *Puter {
	return &Puter{
		platform: platform, modelID: modelID, apiKey: apiKey, timeout: timeout,
		http: newAdapterClient(timeout),
		base: puterBase,
	}
}

// WithTestBase overrides the upstream base URL (used by tests).
func (p *Puter) WithTestBase(u string) *Puter { p.base = u; return p }

func (p *Puter) Platform() string          { return p.platform }
func (p *Puter) ModelID() string           { return p.modelID }
func (p *Puter) KeyID() int64              { return p.keyID }
func (p *Puter) WithKeyID(id int64) *Puter { p.keyID = id; return p }

// — Wire types —

type puterEvent struct {
	Type         string  `json:"type"`
	Content      *string `json:"content,omitempty"`
	Delta        *string `json:"delta,omitempty"`
	Usage        *Usage  `json:"usage,omitempty"`
	FinishReason string  `json:"finish_reason,omitempty"`
	Text         string  `json:"text,omitempty"`
}

func (p *Puter) buildBody(req *ChatRequest) []byte {
	// Puter uses the standard OpenAI chat completion shape internally
	// but the driver endpoint wraps it differently
	body := map[string]any{
		"driver_name": "puter",
		"method":      "chat",
		"parameters": map[string]any{
			"model":    p.modelID,
			"messages": toPuterMessages(req.Messages),
		},
	}
	if req.MaxTokens > 0 {
		body["parameters"].(map[string]any)["max_tokens"] = req.MaxTokens
	}
	if req.Temperature != nil {
		body["parameters"].(map[string]any)["temperature"] = *req.Temperature
	}
	b, _ := json.Marshal(body)
	return b
}

func toPuterMessages(messages []ChatMessage) []map[string]any {
	out := make([]map[string]any, 0, len(messages))
	for _, m := range messages {
		text := msgText(m)
		out = append(out, map[string]any{
			"role":    m.Role,
			"content": text,
		})
	}
	return out
}

// — Chat —

func (p *Puter) Chat(ctx context.Context, req *ChatRequest) (*ChatResponse, error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.base+"/drivers/call", bytes.NewReader(p.buildBody(req)))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if p.apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)
	}

	resp, err := p.http.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("puter: HTTP %d: %s", resp.StatusCode, snippet(b))
	}

	var pr map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&pr); err != nil {
		return nil, fmt.Errorf("puter: decode: %w", err)
	}
	return puterToChatResponse(pr, p.modelID), nil
}

func puterToChatResponse(pr map[string]any, modelID string) *ChatResponse {
	out := &ChatResponse{Object: "chat.completion", Model: modelID}
	// Puter returns result in "result" or "data" key
	var data map[string]any
	if r, ok := pr["result"].(map[string]any); ok {
		data = r
	} else if d, ok := pr["data"].(map[string]any); ok {
		data = d
	}
	if data != nil {
		if text, ok := data["text"].(string); ok {
			out.Choices = append(out.Choices, ChatChoice{
				Index:        0,
				Message:      ChatMessage{Role: "assistant", Content: text},
				FinishReason: "stop",
			})
		}
		if u, ok := data["usage"].(map[string]any); ok {
			usage := &Usage{}
			if pt, ok := u["prompt_tokens"].(float64); ok {
				usage.PromptTokens = int(pt)
			}
			if ct, ok := u["completion_tokens"].(float64); ok {
				usage.CompletionTokens = int(ct)
			}
			if tt, ok := u["total_tokens"].(float64); ok {
				usage.TotalTokens = int(tt)
			}
			if usage.PromptTokens > 0 || usage.CompletionTokens > 0 {
				out.Usage = usage
			}
		}
	}
	if len(out.Choices) == 0 {
		out.Choices = append(out.Choices, ChatChoice{
			Index:        0,
			Message:      ChatMessage{Role: "assistant", Content: ""},
			FinishReason: "stop",
		})
	}
	return out
}

// — Stream —

func (p *Puter) Stream(ctx context.Context, req *ChatRequest, onChunk func(data string) error) error {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.base+"/drivers/call", bytes.NewReader(p.buildBody(req)))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")
	if p.apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)
	}

	resp, err := p.http.Do(httpReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("puter: HTTP %d: %s", resp.StatusCode, snippet(b))
	}

	dec := json.NewDecoder(resp.Body)
	emittedFinish := false
	sawText := false
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		var ev puterEvent
		if err := dec.Decode(&ev); err != nil {
			if err == io.EOF {
				break
			}
			return err
		}
		// Puter streaming uses event types
		switch ev.Type {
		case "message_start":
			// no-op
		case "content_block_delta":
			sawText = true
			delta := ""
			if ev.Delta != nil {
				delta = *ev.Delta
			}
			if delta != "" {
				ch := map[string]any{
					"id": "puter-stream", "object": "chat.completion.chunk", "model": p.modelID,
					"choices": []map[string]any{{"index": 0, "delta": map[string]any{"content": delta}, "finish_reason": nil}},
				}
				if b, err := json.Marshal(ch); err == nil {
					if err := onChunk(string(b)); err != nil {
						return err
					}
				}
			}
		case "usage":
			// usage event - no-op for chunks
		case "message_stop", "end":
			if !emittedFinish {
				emittedFinish = true
				ch := map[string]any{
					"id": "puter-stream", "object": "chat.completion.chunk", "model": p.modelID,
					"choices": []map[string]any{{"index": 0, "delta": map[string]any{}, "finish_reason": "stop"}},
				}
				if b, err := json.Marshal(ch); err == nil {
					if err := onChunk(string(b)); err != nil {
						return err
					}
				}
				return nil
			}
		}
	}
	if !emittedFinish {
		if sawText {
			ch := map[string]any{
				"id": "puter-stream", "object": "chat.completion.chunk", "model": p.modelID,
				"choices": []map[string]any{{"index": 0, "delta": map[string]any{}, "finish_reason": "stop"}},
			}
			if b, err := json.Marshal(ch); err == nil {
				return onChunk(string(b))
			}
		}
	}
	return nil
}

func (p *Puter) WithKeyID0() *Puter { p.keyID = 0; return p }
