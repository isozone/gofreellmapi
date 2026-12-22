package provider

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// SpeechFlow provides file transcription only (no chat, no TTS).
// Auth: keyId:keySecret (neither half is a bearer token).
// Endpoint: https://api.speechflow.io/asr/file/v1/
// Model must be "speechflow-asr"; response_format: text|json|verbose_json.
type SpeechFlow struct {
	platform string
	modelID  string
	keyID    int64
	cred     string // the full "keyId:keySecret" credential
	timeout  time.Duration
}

func NewSpeechFlow(platform, modelID, key string, timeout time.Duration) *SpeechFlow {
	return &SpeechFlow{platform: platform, modelID: modelID, cred: key, timeout: timeout}
}

// ParseSpeechFlowCredentials splits "keyId:keySecret" into its two halves.
func ParseSpeechFlowCredentials(value string) (keyID, keySecret string, ok bool) {
	i := strings.IndexByte(value, ':')
	if i <= 0 || i == len(value)-1 {
		return "", "", false
	}
	return value[:i], value[i+1:], true
}

func (s *SpeechFlow) Platform() string               { return s.platform }
func (s *SpeechFlow) ModelID() string                { return s.modelID }
func (s *SpeechFlow) KeyID() int64                   { return s.keyID }
func (s *SpeechFlow) WithKeyID(id int64) *SpeechFlow { s.keyID = id; return s }

func (s *SpeechFlow) Chat(ctx context.Context, req *ChatRequest) (*ChatResponse, error) {
	return nil, fmt.Errorf("speechflow: chat not supported (file transcription only)")
}

func (s *SpeechFlow) Stream(ctx context.Context, req *ChatRequest, onChunk func(data string) error) error {
	return fmt.Errorf("speechflow: stream not supported (file transcription only)")
}
