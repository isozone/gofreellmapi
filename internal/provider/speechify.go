package provider

import (
	"context"
	"fmt"
	"time"
)

// Speechify is TTS-only (https://api.speechify.ai/v1/audio/speech). The
// Node provider exposes credential management only; synthesis is dispatched
// by the media service. Stub so the registry can route media models; chat
// and stream return errors.
type Speechify struct {
	platform string
	modelID  string
	keyID    int64
	apiKey   string
	timeout  time.Duration
}

// NewSpeechify returns a Speechify media adapter. The key is a plain Bearer
// token; the Speechify-Version header is added by the media service layer.
func NewSpeechify(platform, modelID, key string, timeout time.Duration) *Speechify {
	return &Speechify{platform: platform, modelID: modelID, apiKey: key, timeout: timeout}
}

func (s *Speechify) Platform() string              { return s.platform }
func (s *Speechify) ModelID() string               { return s.modelID }
func (s *Speechify) KeyID() int64                  { return s.keyID }
func (s *Speechify) WithKeyID(id int64) *Speechify { s.keyID = id; return s }

func (s *Speechify) Chat(ctx context.Context, req *ChatRequest) (*ChatResponse, error) {
	return nil, fmt.Errorf("speechify: chat not supported (TTS-only)")
}

func (s *Speechify) Stream(ctx context.Context, req *ChatRequest, onChunk func(data string) error) error {
	return fmt.Errorf("speechify: stream not supported (TTS-only)")
}
