package provider

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// — Jamai —

func TestJamai_ChatSuccess(t *testing.T) {
	f := newFakeUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("X-PROJECT-ID"); got != "proj_p1" {
			t.Errorf("X-PROJECT-ID = %q", got)
		}
		writeJSONResponse(w, 200, map[string]any{
			"choices": []map[string]any{{"message": map[string]any{"content": "yo"}, "finish_reason": "stop"}},
			"usage":   map[string]any{"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2},
		})
	})
	defer f.Close()
	j, err := NewJamai("jamai", "m1", "proj_p1:jamai_pat_p1", 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	j.WithTestBase(f.URL)
	resp, err := j.Chat(context.Background(), &ChatRequest{Messages: []ChatMessage{{Role: "user", Content: "hi"}}})
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if resp.Choices[0].Message.Content != "yo" {
		t.Errorf("content = %q", resp.Choices[0].Message.Content)
	}
}

func TestJamai_ChatHTTPError(t *testing.T) {
	f := newFakeUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSONResponse(w, 429, map[string]any{"error": "rate"})
	})
	defer f.Close()
	j, _ := NewJamai("jamai", "m1", "proj_p1:jamai_pat_p1", 5*time.Second)
	j.WithTestBase(f.URL)
	_, err := j.Chat(context.Background(), &ChatRequest{})
	if err == nil || !strings.Contains(err.Error(), "429") {
		t.Errorf("want 429: %v", err)
	}
}

func TestJamai_ChatDecodeError(t *testing.T) {
	f := newFakeUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		io.WriteString(w, "xx")
	})
	defer f.Close()
	j, _ := NewJamai("jamai", "m1", "proj_p1:jamai_pat_p1", 5*time.Second)
	j.WithTestBase(f.URL)
	_, err := j.Chat(context.Background(), &ChatRequest{})
	if err == nil || !strings.Contains(err.Error(), "decode") {
		t.Errorf("want decode: %v", err)
	}
}

func TestJamai_StreamSuccess(t *testing.T) {
	f := newFakeUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(200)
		w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"a\"}}]}\n\n"))
		w.Write([]byte("data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\n"))
	})
	defer f.Close()
	j, _ := NewJamai("jamai", "m1", "proj_p1:jamai_pat_p1", 5*time.Second)
	j.WithTestBase(f.URL)
	var got []string
	err := j.Stream(context.Background(), &ChatRequest{}, func(d string) error { got = append(got, d); return nil })
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	if len(got) == 0 {
		t.Error("no chunks")
	}
}

func TestJamai_StreamHTTPError(t *testing.T) {
	f := newFakeUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSONResponse(w, 503, map[string]any{"error": "down"})
	})
	defer f.Close()
	j, _ := NewJamai("jamai", "m1", "proj_p1:jamai_pat_p1", 5*time.Second)
	j.WithTestBase(f.URL)
	err := j.Stream(context.Background(), &ChatRequest{}, func(d string) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "503") {
		t.Errorf("want 503: %v", err)
	}
}

// — Puter —

func TestPuter_ChatSuccess(t *testing.T) {
	f := newFakeUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/drivers/call" {
			t.Errorf("path %s", r.URL.Path)
		}
		writeJSONResponse(w, 200, map[string]any{
			"result": map[string]any{
				"text":  "hello",
				"usage": map[string]any{"prompt_tokens": 2, "completion_tokens": 3, "total_tokens": 5},
			},
		})
	})
	defer f.Close()
	p := NewPuter("puter", "m1", "k", 5*time.Second).WithTestBase(f.URL)
	resp, err := p.Chat(context.Background(), &ChatRequest{Messages: []ChatMessage{{Role: "user", Content: "hi"}}})
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if resp.Choices[0].Message.Content != "hello" {
		t.Errorf("content = %q", resp.Choices[0].Message.Content)
	}
	if resp.Usage.TotalTokens != 5 {
		t.Errorf("total = %d", resp.Usage.TotalTokens)
	}
}

func TestPuter_ChatHTTPError(t *testing.T) {
	f := newFakeUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSONResponse(w, 403, map[string]any{"error": "nope"})
	})
	defer f.Close()
	p := NewPuter("puter", "m1", "k", 5*time.Second).WithTestBase(f.URL)
	_, err := p.Chat(context.Background(), &ChatRequest{})
	if err == nil || !strings.Contains(err.Error(), "403") {
		t.Errorf("want 403: %v", err)
	}
}

func TestPuter_StreamSuccess(t *testing.T) {
	f := newFakeUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		w.Write([]byte("{\"type\":\"content_block_delta\",\"delta\":\"x\"}\n"))
		w.Write([]byte("{\"type\":\"message_stop\"}\n"))
	})
	defer f.Close()
	p := NewPuter("puter", "m1", "k", 5*time.Second).WithTestBase(f.URL)
	var got []string
	err := p.Stream(context.Background(), &ChatRequest{}, func(d string) error { got = append(got, d); return nil })
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	if len(got) < 1 {
		t.Error("no chunks")
	}
	if !strings.Contains(got[0], "x") {
		t.Errorf("content = %q", got[0])
	}
}

func TestPuter_StreamHTTPError(t *testing.T) {
	f := newFakeUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSONResponse(w, 500, map[string]any{"error": "bad"})
	})
	defer f.Close()
	p := NewPuter("puter", "m1", "k", 5*time.Second).WithTestBase(f.URL)
	err := p.Stream(context.Background(), &ChatRequest{}, func(d string) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "500") {
		t.Errorf("want 500: %v", err)
	}
}

// — Sail —

func TestSail_ChatDirectSuccess(t *testing.T) {
	f := newFakeUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet { // poll: respond completed
			writeJSONResponse(w, 200, map[string]any{
				"status": "completed",
				"output": []map[string]any{{"type": "message", "content": []map[string]any{{"text": "yo"}}}},
				"usage":  map[string]any{"input_tokens": 1, "output_tokens": 1, "total_tokens": 2},
			})
			return
		}
		writeJSONResponse(w, 200, map[string]any{
			"status": "completed",
			"output": []map[string]any{{"type": "message", "content": []map[string]any{{"text": "yo"}}}},
		})
	})
	defer f.Close()
	s := NewSail("sail", "m1", "k", 5*time.Second).WithTestBase(f.URL)
	resp, err := s.Chat(context.Background(), &ChatRequest{Messages: []ChatMessage{{Role: "user", Content: "hi"}}})
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if resp.Choices[0].Message.Content != "yo" {
		t.Errorf("content = %q", resp.Choices[0].Message.Content)
	}
}

func TestSail_ChatBackgroundPoll(t *testing.T) {
	f := newFakeUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			writeJSONResponse(w, 200, map[string]any{
				"status": "completed",
				"output": []map[string]any{{"type": "message", "content": []map[string]any{{"text": "p"}}}},
			})
			return
		}
		// first submit returns a job id
		writeJSONResponse(w, 200, map[string]any{"id": "job1", "status": "in_progress"})
	})
	defer f.Close()
	s := NewSail("sail", "m1", "k", 5*time.Second).WithTestBase(f.URL)
	resp, err := s.Chat(context.Background(), &ChatRequest{})
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if resp.Choices[0].Message.Content != "p" {
		t.Errorf("content = %q", resp.Choices[0].Message.Content)
	}
}

func TestSail_ChatSubmitError(t *testing.T) {
	f := newFakeUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			writeJSONResponse(w, 200, map[string]any{"status": "completed"})
			return
		}
		writeJSONResponse(w, 502, map[string]any{"error": "bad"})
	})
	defer f.Close()
	s := NewSail("sail", "m1", "k", 5*time.Second).WithTestBase(f.URL)
	_, err := s.Chat(context.Background(), &ChatRequest{})
	if err == nil || !strings.Contains(err.Error(), "502") {
		t.Errorf("want 502: %v", err)
	}
}

func TestSail_ChatPollError(t *testing.T) {
	f := newFakeUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			writeJSONResponse(w, 404, map[string]any{"error": "gone"})
			return
		}
		writeJSONResponse(w, 200, map[string]any{"id": "job2", "status": "in_progress"})
	})
	defer f.Close()
	s := NewSail("sail", "m1", "k", 5*time.Second).WithTestBase(f.URL)
	s.pollEvery = time.Millisecond
	_, err := s.Chat(context.Background(), &ChatRequest{})
	if err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("want 404: %v", err)
	}
}

func TestSail_StreamSuccess(t *testing.T) {
	f := newFakeUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSONResponse(w, 200, map[string]any{
			"status": "completed",
			"output": []map[string]any{{"type": "message", "content": []map[string]any{{"text": "s"}}}},
		})
	})
	defer f.Close()
	s := NewSail("sail", "m1", "k", 5*time.Second).WithTestBase(f.URL)
	var got []string
	err := s.Stream(context.Background(), &ChatRequest{}, func(d string) error { got = append(got, d); return nil })
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	if len(got) != 1 || !strings.Contains(got[0], "s") {
		t.Errorf("got %v", got)
	}
}
