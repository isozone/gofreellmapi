package provider

import (
	"context"
	"fmt"
	"time"
)

// Varosity provides image, speech/music and video generation (no chat).
// Base URL: https://api.varosity.ai. Stub adapter for media routing.
type Varosity struct {
	platform string
	modelID  string
	keyID    int64
	apiKey   string
	timeout  time.Duration
}

func NewVarosity(platform, modelID, key string, timeout time.Duration) *Varosity {
	return &Varosity{platform: platform, modelID: modelID, apiKey: key, timeout: timeout}
}

func (v *Varosity) Platform() string             { return v.platform }
func (v *Varosity) ModelID() string              { return v.modelID }
func (v *Varosity) KeyID() int64                 { return v.keyID }
func (v *Varosity) WithKeyID(id int64) *Varosity { v.keyID = id; return v }

func (v *Varosity) Chat(ctx context.Context, req *ChatRequest) (*ChatResponse, error) {
	return nil, fmt.Errorf("varosity: chat not supported (image/speech/video only)")
}

func (v *Varosity) Stream(ctx context.Context, req *ChatRequest, onChunk func(data string) error) error {
	return fmt.Errorf("varosity: stream not supported (image/speech/video only)")
}
