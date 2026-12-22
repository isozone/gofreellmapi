package provider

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

// Aclide implements the aclide.com/v1 Responses API.
// Aclide exposes Responses (not Chat Completions); streaming clients receive
// buffered chunks.
type Aclide struct {
	platform string
	modelID  string
	apiKey   string
	keyID    int64
	timeout  time.Duration
	http     *http.Client
	base     string
}

const aclideBase = "https://aclide.com/v1"

func NewAclide(platform, modelID, apiKey string, timeout time.Duration) *Aclide {
	return &Aclide{
		platform: platform, modelID: modelID, apiKey: apiKey, timeout: timeout,
		http: &http.Client{},
		base: aclideBase,
	}
}

func (a *Aclide) Platform() string           { return a.platform }
func (a *Aclide) ModelID() string            { return a.modelID }
func (a *Aclide) KeyID() int64               { return a.keyID }
func (a *Aclide) WithKeyID(id int64) *Aclide { a.keyID = id; return a }

// WithTestBase overrides the upstream base URL (used by tests).
func (a *Aclide) WithTestBase(u string) *Aclide { a.base = u; return a }

// — Wire types —

type aclideRespItem struct {
	Type      string           `json:"type,omitempty"`
	CallID    string           `json:"call_id,omitempty"`
	Name      string           `json:"name,omitempty"`
	Arguments string           `json:"arguments,omitempty"`
	Content   []map[string]any `json:"content,omitempty"`
	Summary   []map[string]any `json:"summary,omitempty"`
}

type aclideResponse struct {
	ID        string           `json:"id,omitempty"`
	Model     string           `json:"model,omitempty"`
	CreatedAt int64            `json:"created_at,omitempty"`
	Status    string           `json:"status,omitempty"`
	Output    []aclideRespItem `json:"output,omitempty"`
	Error     *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
	IncompleteDetails *struct {
		Reason string `json:"reason"`
	} `json:"incomplete_details,omitempty"`
	Usage *struct {
		InputTokens  int `json:"input_tokens"`
		OutputTokens int `json:"output_tokens"`
		TotalTokens  int `json:"total_tokens"`
	} `json:"usage,omitempty"`
}

// — Convert —

func aclideInputItems(messages []ChatMessage) []map[string]any {
	var input []map[string]any
	for _, m := range messages {
		text := msgText(m)
		if m.Role == "tool" {
			input = append(input, map[string]any{
				"type":    "function_call_output",
				"call_id": "unknown",
				"output":  text,
			})
			continue
		}
		if text != "" {
			input = append(input, map[string]any{
				"role":    m.Role,
				"content": text,
			})
		}
	}
	return input
}

func (a *Aclide) buildBody(req *ChatRequest) map[string]any {
	body := map[string]any{
		"model":  a.modelID,
		"input":  aclideInputItems(req.Messages),
		"stream": false,
	}
	if req.MaxTokens > 0 {
		body["max_output_tokens"] = req.MaxTokens
	}
	if req.Temperature != nil {
		body["temperature"] = *req.Temperature
	}
	return body
}

// — Chat —

func (a *Aclide) Chat(ctx context.Context, req *ChatRequest) (*ChatResponse, error) {
	body, err := json.Marshal(a.buildBody(req))
	if err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, a.base+"/responses", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+a.apiKey)

	resp, err := a.http.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("aclide: HTTP %d: %s", resp.StatusCode, snippet(b))
	}

	var ar aclideResponse
	if err := json.NewDecoder(resp.Body).Decode(&ar); err != nil {
		return nil, fmt.Errorf("aclide: decode: %w", err)
	}
	if ar.Error != nil {
		return nil, fmt.Errorf("aclide: %s", ar.Error.Message)
	}
	return aclideToChatResponse(&ar, a.modelID), nil
}

func aclideToChatResponse(ar *aclideResponse, modelID string) *ChatResponse {
	out := &ChatResponse{
		Object: "chat.completion",
		Model:  modelID,
	}
	if ar.Usage != nil {
		out.Usage = &Usage{
			PromptTokens:     ar.Usage.InputTokens,
			CompletionTokens: ar.Usage.OutputTokens,
			TotalTokens:      ar.Usage.TotalTokens,
		}
	}
	// Extract text from output items
	var sb strings.Builder
	hasToolCalls := false
	for _, item := range ar.Output {
		if item.Type == "message" {
			for _, c := range item.Content {
				if t, ok := c["text"].(string); ok {
					sb.WriteString(t)
				}
			}
		}
		if item.Type == "function_call" {
			hasToolCalls = true
		}
	}
	choice := ChatChoice{Index: 0, Message: ChatMessage{Role: "assistant", Content: sb.String()}}
	if hasToolCalls {
		choice.FinishReason = "tool_calls"
	} else {
		choice.FinishReason = "stop"
	}
	out.Choices = append(out.Choices, choice)
	return out
}

// — Stream —

func (a *Aclide) Stream(ctx context.Context, req *ChatRequest, onChunk func(data string) error) error {
	req.Stream = true
	body, err := json.Marshal(a.buildBody(req))
	if err != nil {
		return err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, a.base+"/responses", bytes.NewReader(body))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+a.apiKey)

	resp, err := a.http.Do(httpReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	// SSE parse
	dec := json.NewDecoder(resp.Body)
	emittedFinish := false
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		var chunk struct {
			Type  string `json:"type"`
			Delta *struct {
				Content *string `json:"content,omitempty"`
			} `json:"delta,omitempty"`
			Item *struct {
				Type string `json:"type"`
			} `json:"item,omitempty"`
			FinishReason string `json:"finish_reason,omitempty"`
		}
		if err := dec.Decode(&chunk); err != nil {
			if err == io.EOF {
				break
			}
			return err
		}
		if chunk.FinishReason != "" && !emittedFinish {
			emittedFinish = true
			fr := chunk.FinishReason
			if fr == "" {
				fr = "stop"
			}
			out := map[string]any{
				"id": "aclide-stream", "object": "chat.completion.chunk", "model": a.modelID,
				"choices": []map[string]any{{"index": 0, "delta": map[string]any{}, "finish_reason": fr}},
			}
			if b, err := json.Marshal(out); err == nil {
				return onChunk(string(b))
			}
			return nil
		}
		if chunk.Delta != nil && chunk.Delta.Content != nil {
			out := map[string]any{
				"id": "aclide-stream", "object": "chat.completion.chunk", "model": a.modelID,
				"choices": []map[string]any{{"index": 0, "delta": map[string]any{"content": *chunk.Delta.Content}, "finish_reason": nil}},
			}
			if b, err := json.Marshal(out); err == nil {
				if err := onChunk(string(b)); err != nil {
					return err
				}
			}
		}
	}
	if !emittedFinish {
		return fmt.Errorf("aclide: stream ended unexpectedly")
	}
	return nil
}

func (a *Aclide) WithKeyID0() *Aclide { a.keyID = 0; return a }
