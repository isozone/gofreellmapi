package provider

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestGoogle_ChatSuccess(t *testing.T) {
	f := newFakeUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, ":generateContent") {
			t.Errorf("path = %s", r.URL.Path)
		}
		if got := r.Header.Get("x-goog-api-key"); got != "gk" {
			t.Errorf("key = %q", got)
		}
		writeJSONResponse(w, 200, map[string]any{
			"candidates": []map[string]any{{
				"content":      map[string]any{"parts": []map[string]any{{"text": "gm"}}},
				"finishReason": "STOP",
			}},
			"usageMetadata": map[string]any{"promptTokenCount": 1, "candidatesTokenCount": 2, "totalTokenCount": 3},
		})
	})
	defer f.Close()
	g := NewGoogle("google", "gemini-x", "gk", 5*time.Second).WithTestBase(f.URL)
	resp, err := g.Chat(context.Background(), &ChatRequest{Messages: []ChatMessage{{Role: "user", Content: "hi"}}})
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if resp.Choices[0].Message.Content != "gm" {
		t.Errorf("content = %q", resp.Choices[0].Message.Content)
	}
	if resp.Choices[0].FinishReason != "stop" {
		t.Errorf("finish = %q", resp.Choices[0].FinishReason)
	}
	if resp.Usage.TotalTokens != 3 {
		t.Errorf("total = %d", resp.Usage.TotalTokens)
	}
}

func TestGoogle_ChatErrorObject(t *testing.T) {
	f := newFakeUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSONResponse(w, 400, map[string]any{"error": map[string]any{"message": "bad key", "code": 400}})
	})
	defer f.Close()
	g := NewGoogle("google", "gemini-x", "gk", 5*time.Second).WithTestBase(f.URL)
	_, err := g.Chat(context.Background(), &ChatRequest{})
	if err == nil || !strings.Contains(err.Error(), "bad key") {
		t.Errorf("want bad key: %v", err)
	}
}

func TestGoogle_ChatDecodeError(t *testing.T) {
	f := newFakeUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
		w.Write([]byte("<html>oops</html>"))
	})
	defer f.Close()
	g := NewGoogle("google", "gemini-x", "gk", 5*time.Second).WithTestBase(f.URL)
	_, err := g.Chat(context.Background(), &ChatRequest{})
	if err == nil || !strings.Contains(err.Error(), "decode") {
		t.Errorf("want decode: %v", err)
	}
}

func TestGoogle_StreamSuccess(t *testing.T) {
	f := newFakeUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.RawQuery, "alt=sse") {
			t.Errorf("query = %s", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(200)
		w.Write([]byte("{\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"he\"}]}}]}\n"))
		w.Write([]byte("{\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"llo\"}]},\"finishReason\":\"STOP\"}]}\n"))
	})
	defer f.Close()
	g := NewGoogle("google", "gemini-x", "gk", 5*time.Second).WithTestBase(f.URL)
	var got []string
	err := g.Stream(context.Background(), &ChatRequest{Messages: []ChatMessage{{Role: "user", Content: "hi"}}}, func(d string) error { got = append(got, d); return nil })
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	if len(got) < 2 {
		t.Fatalf("chunks = %d, want >=2", len(got))
	}
	if !strings.Contains(got[0], "he") {
		t.Errorf("first = %q", got[0])
	}
}

func TestGoogle_StreamErrorObject(t *testing.T) {
	f := newFakeUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(200)
		w.Write([]byte("{\"error\":{\"message\":\"quota\"}}\n"))
	})
	defer f.Close()
	g := NewGoogle("google", "gemini-x", "gk", 5*time.Second).WithTestBase(f.URL)
	err := g.Stream(context.Background(), &ChatRequest{}, func(d string) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "quota") {
		t.Errorf("want quota: %v", err)
	}
}
