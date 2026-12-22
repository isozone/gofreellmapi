package provider

import (
	"context"
	"fmt"
	"time"
)

// FreeAi is a speech/transcription/embeddings-only gateway (no chat).
// Base URL: https://api.free.ai. Free accounts share 30K tokens/day.
type FreeAi struct {
	platform string
	modelID  string
	keyID    int64
	apiKey   string
	timeout  time.Duration
}

func NewFreeAi(platform, modelID, key string, timeout time.Duration) *FreeAi {
	return &FreeAi{platform: platform, modelID: modelID, apiKey: key, timeout: timeout}
}

func (f *FreeAi) Platform() string           { return f.platform }
func (f *FreeAi) ModelID() string            { return f.modelID }
func (f *FreeAi) KeyID() int64               { return f.keyID }
func (f *FreeAi) WithKeyID(id int64) *FreeAi { f.keyID = id; return f }

func (f *FreeAi) Chat(ctx context.Context, req *ChatRequest) (*ChatResponse, error) {
	return nil, fmt.Errorf("freeai: chat not supported (speech/transcription/embeddings only)")
}

func (f *FreeAi) Stream(ctx context.Context, req *ChatRequest, onChunk func(data string) error) error {
	return fmt.Errorf("freeai: stream not supported (speech/transcription/embeddings only)")
}
