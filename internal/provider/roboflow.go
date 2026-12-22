package provider

import (
	"context"
	"fmt"
	"time"
)

// Roboflow provides CLIP embeddings only (no chat). Stub adapter.
type Roboflow struct {
	platform string
	modelID  string
	keyID    int64
	apiKey   string
	timeout  time.Duration
}

func NewRoboflow(platform, modelID, key string, timeout time.Duration) *Roboflow {
	return &Roboflow{platform: platform, modelID: modelID, apiKey: key, timeout: timeout}
}

func (r *Roboflow) Platform() string             { return r.platform }
func (r *Roboflow) ModelID() string              { return r.modelID }
func (r *Roboflow) KeyID() int64                 { return r.keyID }
func (r *Roboflow) WithKeyID(id int64) *Roboflow { r.keyID = id; return r }

func (r *Roboflow) Chat(ctx context.Context, req *ChatRequest) (*ChatResponse, error) {
	return nil, fmt.Errorf("roboflow: chat not supported (embeddings only)")
}

func (r *Roboflow) Stream(ctx context.Context, req *ChatRequest, onChunk func(data string) error) error {
	return fmt.Errorf("roboflow: stream not supported (embeddings only)")
}
