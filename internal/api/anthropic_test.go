package api

import (
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gofreellmapi/internal/auth"
	"gofreellmapi/internal/provider"
	"gofreellmapi/internal/router"
	"gofreellmapi/internal/store"
)

func chatUpstream() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var incoming map[string]any
		_ = json.Unmarshal(body, &incoming)
		if b, _ := incoming["stream"].(bool); b {
			w.Header().Set("Content-Type", "text/event-stream")
			w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"Hello\"}}]}\n\n"))
			w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\" world\"},\"finish_reason\":\"stop\"}]}\n\n"))
			w.Write([]byte("data: [DONE]\n\n"))
			return
		}
		w.Write([]byte(`{"id":"u","choices":[{"index":0,"message":{"role":"assistant","content":"Hello world"},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":5,"total_tokens":8}}`))
	}))
}

func newChatServer(t *testing.T) (*httptest.Server, *provider.Registry, string) {
	t.Helper()
	k, _ := hex.DecodeString("0400000000000000000000000000000000000000000000000000000000000004")
	st, err := store.Open(t.TempDir()+"/a.db", k)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.DB.Close() })
	up := chatUpstream()
	t.Cleanup(up.Close)
	reg := provider.NewRegistry()
	reg.Add(provider.NewOpenAICompat("test", "gpt-x", up.URL+"/v1", "key", 10*time.Second, 16))
	tok, _ := st.EnsureUnifiedToken()
	srv := New(reg, router.New(reg, 5*time.Second, 10*time.Second), st, auth.NewSessions(time.Hour), tok)
	ts := httptest.NewServer(srv.Handlers())
	t.Cleanup(ts.Close)
	return ts, reg, tok
}

func postAnth(t *testing.T, url, tok, body string) (int, []byte, http.Header) {
	req, _ := http.NewRequest("POST", url, strings.NewReader(body))
	req.Header.Set("x-api-key", tok) // Anthropic-style header must authenticate too
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, b, resp.Header
}

func TestAnthropicMessages(t *testing.T) {
	ts, _, tok := newChatServer(t)

	// non-stream
	code, body, _ := postAnth(t, ts.URL+"/v1/messages", tok, `{"model":"gpt-x","max_tokens":32,"messages":[{"role":"user","content":[{"type":"text","text":"hi"}]}]}`)
	if code != 200 {
		t.Fatalf("anth non-stream = %d: %s", code, body)
	}
	var out struct {
		Type       string `json:"type"`
		Role       string `json:"role"`
		StopReason string `json:"stop_reason"`
		Content    []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		Usage map[string]int `json:"usage"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("bad json: %v / %s", err, body)
	}
	if out.Type != "message" || out.Role != "assistant" || out.StopReason != "end_turn" {
		t.Fatalf("shape wrong: %+v", out)
	}
	if len(out.Content) != 1 || out.Content[0].Text != "Hello world" {
		t.Fatalf("content wrong: %+v", out.Content)
	}
	if out.Usage["output_tokens"] != 5 {
		t.Fatalf("usage wrong: %+v", out.Usage)
	}

	// stream: collect events
	req, _ := http.NewRequest("POST", ts.URL+"/v1/messages", strings.NewReader(`{"model":"gpt-x","max_tokens":32,"stream":true,"messages":[{"role":"user","content":"hi"}]}`))
	req.Header.Set("x-api-key", tok)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	sc, _ := io.ReadAll(resp.Body)
	evts := string(sc)
	for _, want := range []string{"message_start", "content_block_start", "content_block_delta", "content_block_stop", "message_delta", "message_stop", "text_delta"} {
		if !strings.Contains(evts, want) {
			t.Fatalf("stream missing %q in:\n%s", want, evts)
		}
	}
	if !strings.Contains(evts, "Hello") || !strings.Contains(evts, "world") {
		t.Fatalf("stream missing deltas:\n%s", evts)
	}
}

func TestLegacyCompletions(t *testing.T) {
	ts, _, tok := newChatServer(t)
	req, _ := http.NewRequest("POST", ts.URL+"/v1/completions", strings.NewReader(`{"model":"gpt-x","prompt":"say hi","max_tokens":16}`))
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		t.Fatalf("completions = %d: %s", resp.StatusCode, b)
	}
	var out struct {
		Object  string `json:"object"`
		Choices []struct {
			Text string `json:"text"`
		} `json:"choices"`
	}
	json.Unmarshal(b, &out)
	if out.Object != "text_completion" || out.Choices[0].Text != "Hello world" {
		t.Fatalf("bad completions shape: %s", b)
	}
}

func TestMessagesNoAuth(t *testing.T) {
	ts, _, _ := newChatServer(t)
	resp, _ := http.Post(ts.URL+"/v1/messages", "application/json", strings.NewReader(`{"model":"gpt-x","messages":[]}`))
	if resp != nil {
		resp.Body.Close()
		if resp.StatusCode != 401 {
			t.Fatalf("no-auth /v1/messages = %d, want 401", resp.StatusCode)
		}
	}
}
