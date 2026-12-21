package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestGemini(t *testing.T) {
	ts, _, tok := newChatServer(t) // upstream returns "Hello world" / stream deltas
	auth := http.Header{"Authorization": []string{"Bearer " + tok}, "Content-Type": []string{"application/json"}}

	// model list
	req, _ := http.NewRequest("GET", ts.URL+"/v1beta/models", nil)
	req.Header = auth
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(b), "gpt-x") {
		t.Fatalf("gemini list = %d: %s", resp.StatusCode, b)
	}

	// generateContent
	req, _ = http.NewRequest("POST", ts.URL+"/v1beta/models/gpt-x:generateContent", strings.NewReader(`{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`))
	req.Header = auth
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("gemini generate = %d: %s", resp.StatusCode, b)
	}
	var gr struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
			FinishReason string `json:"finishReason"`
		} `json:"candidates"`
		UsageMetadata map[string]int `json:"usageMetadata"`
	}
	if err := json.Unmarshal(b, &gr); err != nil {
		t.Fatalf("gemini json: %v / %s", err, b)
	}
	if len(gr.Candidates) != 1 || gr.Candidates[0].Content.Parts[0].Text != "Hello world" || gr.Candidates[0].FinishReason != "STOP" {
		t.Fatalf("gemini shape: %+v", gr)
	}
	if gr.UsageMetadata["candidatesTokenCount"] != 5 {
		t.Fatalf("gemini usage: %+v", gr.UsageMetadata)
	}

	// streamGenerateContent
	req, _ = http.NewRequest("POST", ts.URL+"/v1beta/models/gpt-x:streamGenerateContent", strings.NewReader(`{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`))
	req.Header = auth
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	sb, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	ev := string(sb)
	if !strings.Contains(ev, "data:") || !strings.Contains(ev, "Hello") || !strings.Contains(ev, "world") {
		t.Fatalf("gemini stream missing data: %s", ev)
	}

	// no-auth
	resp, _ = http.Post(ts.URL+"/v1beta/models/gpt-x:generateContent", "application/json", strings.NewReader(`{}`))
	if resp != nil {
		resp.Body.Close()
		if resp.StatusCode != 401 {
			t.Fatalf("gemini no-auth = %d want 401", resp.StatusCode)
		}
	}
}
