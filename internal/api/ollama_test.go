package api

import (
	"bufio"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func ollamaDo(t *testing.T, method, url, tok, body string) (int, http.Header, []byte) {
	req, _ := http.NewRequest(method, url, nil)
	if body != "" {
		req.Body = io.NopCloser(strings.NewReader(body))
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, b
}

func TestOllama(t *testing.T) {
	ts, _, tok := newChatServer(t)

	// tags
	code, _, b := ollamaDo(t, "GET", ts.URL+"/api/tags", tok, "")
	if code != 200 || !strings.Contains(string(b), "gpt-x") {
		t.Fatalf("tags = %d: %s", code, b)
	}
	// version
	code, _, _ = ollamaDo(t, "GET", ts.URL+"/api/version", tok, "")
	if code != 200 {
		t.Fatalf("version = %d", code)
	}
	// non-stream chat
	code, _, b = ollamaDo(t, "POST", ts.URL+"/api/chat", tok, `{"model":"gpt-x","stream":false,"messages":[{"role":"user","content":"hi"}]}`)
	if code != 200 {
		t.Fatalf("chat = %d: %s", code, b)
	}
	var cr struct {
		Done    bool `json:"done"`
		Message struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"message"`
		EvalCount int `json:"eval_count"`
	}
	if json.Unmarshal(b, &cr) != nil || !cr.Done || cr.Message.Content != "Hello world" {
		t.Fatalf("chat shape: %s", b)
	}
	// stream chat -> NDJSON
	var hdr http.Header
	code, hdr, _ = ollamaDo(t, "POST", ts.URL+"/api/chat", tok, `{"model":"gpt-x","stream":true,"messages":[{"role":"user","content":"hi"}]}`)
	if code != 200 || !strings.Contains(hdr.Get("Content-Type"), "ndjson") {
		t.Fatalf("stream chat = %d ct=%q", code, hdr.Get("Content-Type"))
	}
	// re-read via a streaming client
	req, _ := http.NewRequest("POST", ts.URL+"/api/chat", strings.NewReader(`{"model":"gpt-x","stream":true,"messages":[{"role":"user","content":"hi"}]}`))
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, _ := http.DefaultClient.Do(req)
	sc := bufio.NewScanner(resp.Body)
	var texts []string
	var lastDone bool
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var o struct {
			Done    bool `json:"done"`
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal([]byte(line), &o) == nil {
			if o.Done {
				lastDone = true
			} else if o.Message.Content != "" {
				texts = append(texts, o.Message.Content)
			}
		}
	}
	resp.Body.Close()
	joined := strings.Join(texts, "")
	if !lastDone || !strings.Contains(joined, "Hello") || !strings.Contains(joined, "world") {
		t.Fatalf("stream NDJSON: done=%v texts=%v", lastDone, texts)
	}
	// generate non-stream
	code, _, b = ollamaDo(t, "POST", ts.URL+"/api/generate", tok, `{"model":"gpt-x","prompt":"hi","stream":false}`)
	var gr struct {
		Response string `json:"response"`
		Done     bool   `json:"done"`
	}
	json.Unmarshal(b, &gr)
	if code != 200 || gr.Response != "Hello world" || !gr.Done {
		t.Fatalf("generate = %d: %s", code, b)
	}
	// no-auth
	resp2, _ := http.Post(ts.URL+"/api/chat", "application/json", strings.NewReader(`{"model":"gpt-x"}`))
	if resp2 != nil {
		resp2.Body.Close()
		if resp2.StatusCode != 401 {
			t.Fatalf("no-auth = %d want 401", resp2.StatusCode)
		}
	}
}
