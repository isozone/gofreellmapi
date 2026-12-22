package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"gofreellmapi/internal/auth"
	"gofreellmapi/internal/provider"
	"gofreellmapi/internal/router"
	"gofreellmapi/internal/store"
)

// compressProvider simulates a cheap model that returns a valid compressed JSON array.
type compressProvider struct{}

func (c compressProvider) Platform() string { return "mock" }
func (c compressProvider) ModelID() string  { return "compress" }
func (c compressProvider) KeyID() int64     { return 0 }
func (c compressProvider) Chat(ctx context.Context, req *provider.ChatRequest) (*provider.ChatResponse, error) {
	compressed := `[{"role":"system","content":"shorter"},{"role":"user","content":"condensed"}]`
	return &provider.ChatResponse{Choices: []provider.ChatChoice{{Message: provider.ChatMessage{Role: "assistant", Content: compressed}}}}, nil
}
func (c compressProvider) Stream(ctx context.Context, req *provider.ChatRequest, onChunk func(string) error) error {
	return nil
}

func TestMaybeCompressPrompt_Valid(t *testing.T) {
	k := make([]byte, 32)
	st, _ := store.Open(t.TempDir()+"/c.db", k)
	defer st.DB.Close()
	reg := provider.NewRegistry()
	reg.Add(compressProvider{})
	rt := router.New(reg, 5*time.Second, 30*time.Second)
	srv := New(reg, rt, st, auth.NewSessions(time.Hour), "tok")

	req := &provider.ChatRequest{
		Model: "target",
		Messages: []provider.ChatMessage{
			{Role: "system", Content: "You are a helpful assistant with 5000 words of instructions"},
			{Role: "user", Content: "a very long conversation turn"},
			{Role: "assistant", Content: "a long response"},
			{Role: "user", Content: "another turn"},
		},
	}
	out, ok := srv.maybeCompressPrompt(context.Background(), req)
	if !ok {
		t.Fatal("expected compression to succeed")
	}
	if len(out) >= len(req.Messages) {
		t.Fatalf("compressed %d msgs should be shorter than original %d", len(out), len(req.Messages))
	}
	if out[0].Role != "system" {
		t.Fatalf("first message should be system, got %q", out[0].Role)
	}
}

func TestMaybeCompressPrompt_NoCandidates(t *testing.T) {
	k := make([]byte, 32)
	st, _ := store.Open(t.TempDir()+"/c2.db", k)
	defer st.DB.Close()
	reg := provider.NewRegistry()
	reg.Add(okProvider{"fast", "m1"})
	rt := router.New(reg, 5*time.Second, 30*time.Second)
	srv := New(reg, rt, st, auth.NewSessions(time.Hour), "tok")

	req := &provider.ChatRequest{Model: "m1", Messages: []provider.ChatMessage{{Role: "user", Content: "hi"}}}
	if _, ok := srv.maybeCompressPrompt(context.Background(), req); ok {
		t.Fatal("expected compression to be skipped when no compress model is available")
	}
}

func TestChatPromptCompress_Enabled(t *testing.T) {
	k := make([]byte, 32)
	st, _ := store.Open(t.TempDir()+"/c3.db", k)
	defer st.DB.Close()
	reg := provider.NewRegistry()
	reg.Add(compressProvider{})
	reg.Add(okProvider{"fast", "m1"})
	rt := router.New(reg, 5*time.Second, 30*time.Second)
	srv := New(reg, rt, st, auth.NewSessions(time.Hour), "tok")
	srv.SetPromptCompression(true)

	body := map[string]any{
		"model":  "m1",
		"stream": false,
		"messages": []map[string]any{
			{"role": "system", "content": "long system"},
			{"role": "user", "content": "turn 1"},
			{"role": "assistant", "content": "resp 1"},
			{"role": "user", "content": "turn 2"},
		},
	}
	b, _ := json.Marshal(body)
	httpReq := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(b))
	httpReq.Header.Set("x-prompt-compress", "1")
	httpReq.Header.Set("Authorization", "Bearer tok")
	rec := httptest.NewRecorder()
	srv.chat(rec, httpReq)
	if rec.Code != 200 {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestChatNoCompressWhenDisabled(t *testing.T) {
	k := make([]byte, 32)
	st, _ := store.Open(t.TempDir()+"/c4.db", k)
	defer st.DB.Close()
	reg := provider.NewRegistry()
	reg.Add(compressProvider{})
	reg.Add(okProvider{"fast", "m1"})
	rt := router.New(reg, 5*time.Second, 30*time.Second)
	srv := New(reg, rt, st, auth.NewSessions(time.Hour), "tok")

	body := map[string]any{
		"model":  "m1",
		"stream": false,
		"messages": []map[string]any{
			{"role": "system", "content": "long system"},
			{"role": "user", "content": "turn 1"},
			{"role": "assistant", "content": "resp 1"},
			{"role": "user", "content": "turn 2"},
		},
	}
	b, _ := json.Marshal(body)
	httpReq := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(b))
	httpReq.Header.Set("x-prompt-compress", "1")
	httpReq.Header.Set("Authorization", "Bearer tok")
	rec := httptest.NewRecorder()
	srv.chat(rec, httpReq)
	if rec.Code != 200 {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
