package provider

import (
	"context"
	"fmt"
	"time"
)

// SttAi provides file transcription only (no chat, no TTS). Keyless platform.
// Validity is established by the first transcription request.
type SttAi struct {
	platform string
	modelID  string
	keyID    int64
	apiKey   string
	timeout  time.Duration
}

func NewSttAi(platform, modelID, key string, timeout time.Duration) *SttAi {
	return &SttAi{platform: platform, modelID: modelID, apiKey: key, timeout: timeout}
}

func (s *SttAi) Platform() string          { return s.platform }
func (s *SttAi) ModelID() string           { return s.modelID }
func (s *SttAi) KeyID() int64              { return s.keyID }
func (s *SttAi) WithKeyID(id int64) *SttAi { s.keyID = id; return s }

func (s *SttAi) Chat(ctx context.Context, req *ChatRequest) (*ChatResponse, error) {
	return nil, fmt.Errorf("sttai: chat not supported (file transcription only)")
}

func (s *SttAi) Stream(ctx context.Context, req *ChatRequest, onChunk func(data string) error) error {
	return fmt.Errorf("sttai: stream not supported (file transcription only)")
}
