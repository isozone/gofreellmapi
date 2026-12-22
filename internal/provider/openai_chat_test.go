package provider

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestOpenAICompat_ChatSuccess(t *testing.T) {
	f := newFakeUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer sk" {
			t.Errorf("auth = %q", got)
		}
		writeJSONResponse(w, 200, map[string]any{
			"object":  "chat.completion",
			"model":   "gpt-x",
			"choices": []map[string]any{{"index": 0, "message": map[string]any{"role": "assistant", "content": "hey"}, "finish_reason": "stop"}},
			"usage":   map[string]any{"prompt_tokens": 3, "completion_tokens": 4, "total_tokens": 7},
		})
	})
	defer f.Close()
	p := NewOpenAICompat("test", "gpt-x", f.URL, "sk", 5*time.Second, 8)
	resp, err := p.Chat(context.Background(), &ChatRequest{Messages: []ChatMessage{{Role: "user", Content: "hi"}}})
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if resp.Choices[0].Message.Content != "hey" {
		t.Errorf("content = %q", resp.Choices[0].Message.Content)
	}
	if resp.Usage.TotalTokens != 7 {
		t.Errorf("total = %d", resp.Usage.TotalTokens)
	}
}

func TestOpenAICompat_ChatHTTPError(t *testing.T) {
	f := newFakeUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSONResponse(w, 500, map[string]any{"error": "boom"})
	})
	defer f.Close()
	p := NewOpenAICompat("test", "gpt-x", f.URL, "sk", 5*time.Second, 8)
	_, err := p.Chat(context.Background(), &ChatRequest{})
	if err == nil || !strings.Contains(err.Error(), "500") {
		t.Errorf("want 500: %v", err)
	}
}

func TestOpenAICompat_ChatDecodeError(t *testing.T) {
	f := newFakeUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		w.Write([]byte("nope"))
	})
	defer f.Close()
	p := NewOpenAICompat("test", "gpt-x", f.URL, "sk", 5*time.Second, 8)
	_, err := p.Chat(context.Background(), &ChatRequest{})
	if err == nil || !strings.Contains(err.Error(), "decode") {
		t.Errorf("want decode: %v", err)
	}
}

func TestOpenAICompat_StreamSuccess(t *testing.T) {
	f := newFakeUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(200)
		w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"a\"}}]}\n\n"))
		w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"b\"}}]}\n\n"))
		w.Write([]byte("data: [DONE]\n\n"))
	})
	defer f.Close()
	p := NewOpenAICompat("test", "gpt-x", f.URL, "sk", 5*time.Second, 8)
	var got []string
	err := p.Stream(context.Background(), &ChatRequest{}, func(d string) error { got = append(got, d); return nil })
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("chunks = %d, want 2", len(got))
	}
}

func TestOpenAICompat_StreamHTTPError(t *testing.T) {
	f := newFakeUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSONResponse(w, 429, map[string]any{"error": "slow down"})
	})
	defer f.Close()
	p := NewOpenAICompat("test", "gpt-x", f.URL, "sk", 5*time.Second, 8)
	err := p.Stream(context.Background(), &ChatRequest{}, func(d string) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "429") {
		t.Errorf("want 429: %v", err)
	}
}

func TestOpenAICompat_ChatTimeout(t *testing.T) {
	f := newFakeUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
		writeJSONResponse(w, 200, map[string]any{})
	})
	defer f.Close()
	p := NewOpenAICompat("test", "gpt-x", f.URL, "sk", 50*time.Millisecond, 8)
	_, err := p.Chat(context.Background(), &ChatRequest{})
	if err == nil {
		t.Error("want timeout error")
	}
}

func TestOpenAICompat_ChatContextCancel(t *testing.T) {
	f := newFakeUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
		writeJSONResponse(w, 200, map[string]any{})
	})
	defer f.Close()
	p := NewOpenAICompat("test", "gpt-x", f.URL, "sk", 5*time.Second, 8)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := p.Chat(ctx, &ChatRequest{})
	if err == nil {
		t.Error("want cancel error")
	}
}
