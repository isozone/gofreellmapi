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

// Sail implements the Sail Research Responses API with background mode + poll.
// Every request uses background: true and polls until completion.
// Base: https://api.sailresearch.com/v1
type Sail struct {
	platform  string
	modelID   string
	apiKey    string
	keyID     int64
	timeout   time.Duration
	pollEvery time.Duration
	http      *http.Client
	base      string
}

const sailBase = "https://api.sailresearch.com/v1"

func NewSail(platform, modelID, apiKey string, timeout time.Duration) *Sail {
	return &Sail{
		platform:  platform,
		modelID:   modelID,
		apiKey:    apiKey,
		timeout:   timeout,
		pollEvery: time.Second,
		http:      newAdapterClient(timeout),
		base:      sailBase,
	}
}

// WithTestBase overrides the upstream base URL (used by tests).
func (s *Sail) WithTestBase(u string) *Sail { s.base = u; return s }

func (s *Sail) Platform() string         { return s.platform }
func (s *Sail) ModelID() string          { return s.modelID }
func (s *Sail) KeyID() int64             { return s.keyID }
func (s *Sail) WithKeyID(id int64) *Sail { s.keyID = id; return s }

type sailOutputItem struct {
	ID      string `json:"id,omitempty"`
	Type    string `json:"type,omitempty"`
	Role    string `json:"role,omitempty"`
	Content []struct {
		Type string `json:"type,omitempty"`
		Text string `json:"text,omitempty"`
	} `json:"content,omitempty"`
	CallID    string `json:"call_id,omitempty"`
	Name      string `json:"name,omitempty"`
	Arguments string `json:"arguments,omitempty"`
}

type sailResponse struct {
	ID     string           `json:"id,omitempty"`
	Model  string           `json:"model,omitempty"`
	Status string           `json:"status,omitempty"`
	Output []sailOutputItem `json:"output,omitempty"`
	Error  *struct {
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

func (s *Sail) buildBody(req *ChatRequest) []byte {
	body := map[string]any{
		"model":      s.modelID,
		"input":      sailInputItems(req.Messages),
		"background": true,
	}
	if req.MaxTokens > 0 {
		body["max_output_tokens"] = req.MaxTokens
	}
	if req.Temperature != nil {
		body["temperature"] = *req.Temperature
	}
	b, _ := json.Marshal(body)
	return b
}

func sailInputItems(messages []ChatMessage) []map[string]any {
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

func (s *Sail) Chat(ctx context.Context, req *ChatRequest) (*ChatResponse, error) {
	resp, jobID, err := s.submit(ctx, s.buildBody(req))
	if err != nil {
		return nil, err
	}
	if jobID == "" {
		return sailToChatResponse(resp, s.modelID), nil
	}
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(s.pollEvery):
		}
		pollResp, err := s.poll(s.http, jobID)
		if err != nil {
			return nil, err
		}
		switch pollResp.Status {
		case "completed":
			return sailToChatResponse(pollResp, s.modelID), nil
		case "failed", "incomplete", "cancelled":
			if pollResp.Error != nil {
				return nil, fmt.Errorf("sail: %s", pollResp.Error.Message)
			}
			return sailToChatResponse(pollResp, s.modelID), nil
		}
	}
}

func (s *Sail) submit(ctx context.Context, body []byte) (*sailResponse, string, error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, s.base+"/responses", bytes.NewReader(body))
	if err != nil {
		return nil, "", err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+s.apiKey)

	resp, err := s.http.Do(httpReq)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		rb, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, "", fmt.Errorf("sail: HTTP %d: %s", resp.StatusCode, snippet(rb))
	}

	var sr sailResponse
	if err := json.NewDecoder(resp.Body).Decode(&sr); err != nil {
		return nil, "", fmt.Errorf("sail: decode: %w", err)
	}
	if sr.ID != "" && sr.Status != "completed" {
		return nil, sr.ID, nil
	}
	return &sr, "", nil
}

func (s *Sail) poll(client *http.Client, jobID string) (*sailResponse, error) {
	httpReq, err := http.NewRequest(http.MethodGet, s.base+"/responses/"+jobID, nil)
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+s.apiKey)

	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		rb, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("sail poll: HTTP %d: %s", resp.StatusCode, snippet(rb))
	}

	var sr sailResponse
	if err := json.NewDecoder(resp.Body).Decode(&sr); err != nil {
		return nil, fmt.Errorf("sail poll: decode: %w", err)
	}
	return &sr, nil
}

func sailToChatResponse(sr *sailResponse, modelID string) *ChatResponse {
	out := &ChatResponse{Object: "chat.completion", Model: modelID}
	if sr.Usage != nil {
		out.Usage = &Usage{
			PromptTokens:     sr.Usage.InputTokens,
			CompletionTokens: sr.Usage.OutputTokens,
			TotalTokens:      sr.Usage.TotalTokens,
		}
	}
	var text string
	hasToolCalls := false
	for _, item := range sr.Output {
		if item.Type == "message" {
			for _, c := range item.Content {
				text += c.Text
			}
		}
		if item.Type == "function_call" {
			hasToolCalls = true
		}
	}
	choice := ChatChoice{
		Index:   0,
		Message: ChatMessage{Role: "assistant", Content: text},
	}
	if hasToolCalls {
		choice.FinishReason = "tool_calls"
	} else {
		choice.FinishReason = "stop"
	}
	out.Choices = append(out.Choices, choice)
	return out
}

func (s *Sail) Stream(ctx context.Context, req *ChatRequest, onChunk func(data string) error) error {
	resp, jobID, err := s.submit(ctx, s.buildBody(req))
	if err != nil {
		return err
	}
	if jobID != "" {
		for {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(s.pollEvery):
			}
			pollResp, err := s.poll(s.http, jobID)
			if err != nil {
				return err
			}
			if pollResp.Status == "completed" {
				resp = pollResp
				break
			}
			if pollResp.Status == "failed" || pollResp.Status == "incomplete" || pollResp.Status == "cancelled" {
				if pollResp.Error != nil {
					return fmt.Errorf("sail: %s", pollResp.Error.Message)
				}
				resp = pollResp
				break
			}
		}
	}
	text := ""
	for _, item := range resp.Output {
		if item.Type == "message" {
			for _, c := range item.Content {
				text += c.Text
			}
		}
	}
	chunk := map[string]any{
		"id":     "sail-stream",
		"object": "chat.completion.chunk",
		"model":  s.modelID,
		"choices": []map[string]any{{
			"index":         0,
			"delta":         map[string]any{"content": text},
			"finish_reason": "stop",
		}},
	}
	b, _ := json.Marshal(chunk)
	return onChunk(string(b))
}

func (s *Sail) WithKeyID0() *Sail { s.keyID = 0; return s }
