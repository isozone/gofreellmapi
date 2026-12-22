package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// — aicride —

func TestAclide_ChatSuccess(t *testing.T) {
	f := newFakeUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/responses" {
			t.Errorf("got %s %s, want POST /responses", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer ak" {
			t.Errorf("Authorization = %q", got)
		}
		writeJSONResponse(w, 200, map[string]any{
			"model":  "a1",
			"output": []map[string]any{{"type": "message", "content": []map[string]any{{"text": "hi"}}}},
			"usage":  map[string]any{"input_tokens": 1, "output_tokens": 2, "total_tokens": 3},
		})
	})
	defer f.Close()
	a := NewAclide("aicride", "a1", "ak", 5*time.Second).WithTestBase(f.URL)
	resp, err := a.Chat(context.Background(), &ChatRequest{Messages: []ChatMessage{{Role: "user", Content: "hi"}}})
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if resp.Choices[0].Message.Content != "hi" {
		t.Errorf("content = %q", resp.Choices[0].Message.Content)
	}
	if resp.Usage.TotalTokens != 3 {
		t.Errorf("total = %d", resp.Usage.TotalTokens)
	}
}

func TestAclide_ChatHTTPError(t *testing.T) {
	f := newFakeUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSONResponse(w, 401, map[string]any{"error": "unauthorized"})
	})
	defer f.Close()
	a := NewAclide("aicride", "a1", "ak", 5*time.Second).WithTestBase(f.URL)
	_, err := a.Chat(context.Background(), &ChatRequest{})
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Errorf("want 401 error, got %v", err)
	}
}

func TestAclide_ChatAPICodeError(t *testing.T) {
	f := newFakeUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSONResponse(w, 200, map[string]any{"error": map[string]any{"message": "boom"}})
	})
	defer f.Close()
	a := NewAclide("aicride", "a1", "ak", 5*time.Second).WithTestBase(f.URL)
	_, err := a.Chat(context.Background(), &ChatRequest{})
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Errorf("want boom, got %v", err)
	}
}

func TestAclide_ChatDecodeError(t *testing.T) {
	f := newFakeUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		io.WriteString(w, "not json")
	})
	defer f.Close()
	a := NewAclide("aicride", "a1", "ak", 5*time.Second).WithTestBase(f.URL)
	_, err := a.Chat(context.Background(), &ChatRequest{})
	if err == nil || !strings.Contains(err.Error(), "decode") {
		t.Errorf("want decode, got %v", err)
	}
}

func TestAclide_StreamSuccess(t *testing.T) {
	f := newFakeUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		w.Write([]byte("{\"delta\":{\"content\":\"he\"}}\n"))
		w.Write([]byte("{\"delta\":{\"content\":\"llo\"}}\n"))
		w.Write([]byte("{\"finish_reason\":\"stop\"}\n"))
	})
	defer f.Close()
	a := NewAclide("aicride", "a1", "ak", 5*time.Second).WithTestBase(f.URL)
	var got []string
	err := a.Stream(context.Background(), &ChatRequest{}, func(d string) error { got = append(got, d); return nil })
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d chunks, want 3", len(got))
	}
	var c1, c3 map[string]any
	json.Unmarshal([]byte(got[0]), &c1)
	json.Unmarshal([]byte(got[2]), &c3)
	d1 := c1["choices"].([]any)[0].(map[string]any)["delta"].(map[string]any)
	if d1["content"] != "he" {
		t.Errorf("first content = %v", d1["content"])
	}
	f3 := c3["choices"].([]any)[0].(map[string]any)["finish_reason"]
	if f3 != "stop" {
		t.Errorf("finish = %v", f3)
	}
}

func TestAclide_StreamNoFinish(t *testing.T) {
	f := newFakeUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		w.Write([]byte("{\"delta\":{\"content\":\"x\"}}\n"))
	})
	defer f.Close()
	a := NewAclide("aicride", "a1", "ak", 5*time.Second).WithTestBase(f.URL)
	err := a.Stream(context.Background(), &ChatRequest{}, func(d string) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "unexpectedly") {
		t.Errorf("want unexpectedly, got %v", err)
	}
}

func TestAclide_StreamContextCancel(t *testing.T) {
	f := newFakeUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		w.Write([]byte("{\"delta\":{\"content\":\"x\"}}\n"))
		// hang so cancel fires
		select {
		case <-r.Context().Done():
		default:
		}
		time.Sleep(500 * time.Millisecond)
	})
	defer f.Close()
	a := NewAclide("aicride", "a1", "ak", 5*time.Second).WithTestBase(f.URL)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	err := a.Stream(ctx, &ChatRequest{}, func(d string) error { return nil })
	if err == nil {
		t.Error("want context error")
	}
}
