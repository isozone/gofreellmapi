package provider

import (
	"context"
	"encoding/json"
)

// ChatMessage is an OpenAI-shaped message. Content is `any` so it accepts both
// a plain string and a multimodal content-part array.
type ChatMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

type ChatRequest struct {
	Model       string          `json:"model"`
	Messages    []ChatMessage   `json:"messages"`
	Stream      bool            `json:"stream"`
	MaxTokens   int             `json:"max_tokens,omitempty"`
	Temperature *float64        `json:"temperature,omitempty"`
	Fusion      json.RawMessage `json:"fusion,omitempty"`
}

type ChatChoice struct {
	Index        int         `json:"index"`
	Message      ChatMessage `json:"message"`
	FinishReason string      `json:"finish_reason"`
}

type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

type ChatResponse struct {
	ID      string       `json:"id"`
	Object  string       `json:"object"`
	Created int64        `json:"created"`
	Model   string       `json:"model"`
	Choices []ChatChoice `json:"choices"`
	Usage   *Usage       `json:"usage,omitempty"`
}

// Provider speaks one upstream gateway. Chat is non-streaming; Stream invokes
// onChunk once per SSE `data:` payload (already unwrapped) and returns when the
// upstream stream ends or ctx is cancelled.
type Provider interface {
	Platform() string
	ModelID() string
	KeyID() int64
	Chat(ctx context.Context, req *ChatRequest) (*ChatResponse, error)
	Stream(ctx context.Context, req *ChatRequest, onChunk func(data string) error) error
}

// decodeUsage is a small helper shared by adapters.
func decodeUsage(raw json.RawMessage) *Usage {
	var u Usage
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &u)
	}
	return &u
}
