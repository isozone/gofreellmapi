package provider

import (
	"context"
	"fmt"
	"time"
)

// Apify is a media+embeddings-only gateway (no chat). Stub adapter that
// implements the Provider interface so the registry can route media models;
// chat/stream return errors. Base URL is https://api.apify.com.
type Apify struct {
	platform string
	modelID  string
	keyID    int64
	apiKey   string
	timeout  time.Duration
}

func NewApify(platform, modelID, key string, timeout time.Duration) *Apify {
	return &Apify{platform: platform, modelID: modelID, apiKey: key, timeout: timeout}
}

func (a *Apify) Platform() string          { return a.platform }
func (a *Apify) ModelID() string           { return a.modelID }
func (a *Apify) KeyID() int64              { return a.keyID }
func (a *Apify) WithKeyID(id int64) *Apify { a.keyID = id; return a }

func (a *Apify) Chat(ctx context.Context, req *ChatRequest) (*ChatResponse, error) {
	return nil, fmt.Errorf("apify: chat not supported (media/embeddings only)")
}

func (a *Apify) Stream(ctx context.Context, req *ChatRequest, onChunk func(data string) error) error {
	return fmt.Errorf("apify: stream not supported (media/embeddings only)")
}
