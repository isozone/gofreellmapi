package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestResponses(t *testing.T) {
	ts, _, tok := newChatServer(t)
	h := http.Header{"Authorization": []string{"Bearer " + tok}, "Content-Type": []string{"application/json"}}

	req, _ := http.NewRequest("POST", ts.URL+"/v1/responses", strings.NewReader(`{"model":"gpt-x","input":"hi there"}`))
	req.Header = h
	resp, _ := http.DefaultClient.Do(req)
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("responses = %d: %s", resp.StatusCode, b)
	}
	var out struct {
		Object     string `json:"object"`
		Status     string `json:"status"`
		OutputText string `json:"output_text"`
		Output     []struct {
			Type    string `json:"type"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"output"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("json: %v / %s", err, b)
	}
	if out.Object != "response" || out.Status != "completed" || out.OutputText != "Hello world" {
		t.Fatalf("shape: %+v", out)
	}
	if len(out.Output) == 0 || out.Output[0].Content[0].Type != "output_text" {
		t.Fatalf("output blocks: %+v", out.Output)
	}

	// array input + stream
	req, _ = http.NewRequest("POST", ts.URL+"/v1/responses", strings.NewReader(`{"model":"gpt-x","stream":true,"input":[{"role":"user","content":[{"type":"input_text","text":"go"}]}]}`))
	req.Header = h
	resp, _ = http.DefaultClient.Do(req)
	sb, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	ev := string(sb)
	for _, want := range []string{"response.created", "response.output_text.delta", "response.completed", "Hello", "world"} {
		if !strings.Contains(ev, want) {
			t.Fatalf("stream missing %q:\n%s", want, ev)
		}
	}
}
