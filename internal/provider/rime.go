package provider

import (
	"context"
	"fmt"
	"time"
)

// Rime provides native TTS and transcription (no chat).
// TTS hosts: https://coda.api.rime.ai/ (coda model) or
// https://mist.api.rime.ai/ (mistv3 model).
// STT: wss://stt.api.rime.ai/ws (WebSocket).
// $50 monthly grant shared across all Rime models.
type Rime struct {
	platform string
	modelID  string
	keyID    int64
	apiKey   string
	timeout  time.Duration
}

func NewRime(platform, modelID, key string, timeout time.Duration) *Rime {
	return &Rime{platform: platform, modelID: modelID, apiKey: key, timeout: timeout}
}

func (r *Rime) Platform() string         { return r.platform }
func (r *Rime) ModelID() string          { return r.modelID }
func (r *Rime) KeyID() int64             { return r.keyID }
func (r *Rime) WithKeyID(id int64) *Rime { r.keyID = id; return r }

func (r *Rime) Chat(ctx context.Context, req *ChatRequest) (*ChatResponse, error) {
	return nil, fmt.Errorf("rime: chat not supported (TTS/transcription only)")
}

func (r *Rime) Stream(ctx context.Context, req *ChatRequest, onChunk func(data string) error) error {
	return fmt.Errorf("rime: stream not supported (TTS/transcription only)")
}
