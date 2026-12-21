package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gofreellmapi/internal/provider"
	"gofreellmapi/internal/router"
	"gofreellmapi/internal/store"
)

type fusionStub struct{ platform, model, text string }

func (f fusionStub) Platform() string { return f.platform }
func (f fusionStub) ModelID() string  { return f.model }
func (f fusionStub) KeyID() int64     { return 0 }
func (f fusionStub) Chat(_ context.Context, req *provider.ChatRequest) (*provider.ChatResponse, error) {
	return &provider.ChatResponse{Choices: []provider.ChatChoice{{Message: provider.ChatMessage{Role: "assistant", Content: f.text}}}}, nil
}
func (f fusionStub) Stream(context.Context, *provider.ChatRequest, func(string) error) error {
	return nil
}

func TestFusionPanelSynthesis(t *testing.T) {
	st, _ := store.Open(t.TempDir()+"/fu.db", make([]byte, 32))
	defer st.DB.Close()
	reg := provider.NewRegistry()
	reg.Add(fusionStub{"p1", "m1", "short A"})
	reg.Add(fusionStub{"p2", "m2", "the much longer and more complete answer B"})
	reg.Add(fusionStub{"judge", "judge-model", "synthesized final"})
	rt := router.New(reg, time.Second, 5*time.Second)
	srv := New(reg, rt, st, nil, "tok")
	req := &provider.ChatRequest{Model: "fusion", Messages: []provider.ChatMessage{{Role: "user", Content: "question"}}}
	out, err := srv.runFusion(context.Background(), req, FusionConfig{Mode: "auto", K: 2, Judge: "judge-model", Strategy: "synthesize", ExposePanel: true})
	if err != nil {
		t.Fatal(err)
	}
	choices := out["choices"].([]map[string]any)
	msg := choices[0]["message"].(map[string]any)
	if msg["content"] != "synthesized final" {
		t.Fatalf("judge answer not used: %#v", msg)
	}
	x := out["x_fusion"].(map[string]any)
	if x["synthesized"] != true || len(x["panel"].([]fusionAnswer)) != 2 || x["judge"] != "judge/judge-model" {
		t.Fatalf("wrong fusion trace: %#v", x)
	}
}

func TestFusionBestOf(t *testing.T) {
	st, _ := store.Open(t.TempDir()+"/fb.db", make([]byte, 32))
	defer st.DB.Close()
	reg := provider.NewRegistry()
	reg.Add(fusionStub{"p1", "m1", "short"})
	reg.Add(fusionStub{"p2", "m2", "a substantially longer answer"})
	srv := New(reg, router.New(reg, time.Second, 5*time.Second), st, nil, "tok")
	out, err := srv.runFusion(context.Background(), &provider.ChatRequest{Model: "fusion"}, FusionConfig{Mode: "auto", K: 2, Strategy: "best_of"})
	if err != nil {
		t.Fatal(err)
	}
	msg := out["choices"].([]map[string]any)[0]["message"].(map[string]any)
	if !strings.Contains(msg["content"].(string), "longer") {
		t.Fatalf("best_of did not choose complete answer: %#v", msg)
	}
}

type fusionFailStub struct{ platform, model string }

func (f fusionFailStub) Platform() string { return f.platform }
func (f fusionFailStub) ModelID() string  { return f.model }
func (f fusionFailStub) KeyID() int64     { return 0 }
func (f fusionFailStub) Chat(context.Context, *provider.ChatRequest) (*provider.ChatResponse, error) {
	return nil, fmt.Errorf("upstream 401: invalid key")
}
func (f fusionFailStub) Stream(context.Context, *provider.ChatRequest, func(string) error) error {
	return nil
}

func TestFusionAutoRefillsFailedSlots(t *testing.T) {
	st, _ := store.Open(t.TempDir()+"/fr.db", make([]byte, 32))
	defer st.DB.Close()
	reg := provider.NewRegistry()
	reg.Add(fusionFailStub{"bad", "m0"})
	reg.Add(fusionStub{"p1", "m1", "answer one"})
	reg.Add(fusionStub{"p2", "m2", "answer two"})
	srv := New(reg, router.New(reg, time.Second, 5*time.Second), st, nil, "tok")
	out, err := srv.runFusion(context.Background(), &provider.ChatRequest{Model: "fusion"}, FusionConfig{Mode: "auto", K: 2, Strategy: "best_of", ExposePanel: true})
	if err != nil {
		t.Fatal(err)
	}
	x := out["x_fusion"].(map[string]any)
	panel := x["panel"].([]fusionAnswer)
	if len(panel) != 3 || panel[0].Status != "failed" || panel[1].Status != "ok" || panel[2].Status != "ok" {
		t.Fatalf("refill panel wrong: %#v", panel)
	}
}

func TestFusionStreamSSE(t *testing.T) {
	st, _ := store.Open(t.TempDir()+"/fs.db", make([]byte, 32))
	defer st.DB.Close()
	reg := provider.NewRegistry()
	reg.Add(fusionStub{"p1", "m1", "answer one"})
	reg.Add(fusionStub{"p2", "m2", "a longer answer two"})
	srv := New(reg, router.New(reg, time.Second, 5*time.Second), st, nil, "tok")
	ts := httptest.NewServer(srv.Handlers())
	defer ts.Close()
	body := `{"model":"fusion","stream":true,"messages":[{"role":"user","content":"hi"}],"fusion":{"mode":"auto","k":2,"strategy":"best_of","expose_panel":true}}`
	rreq, _ := http.NewRequest("POST", ts.URL+"/v1/chat/completions", strings.NewReader(body))
	rreq.Header.Set("Content-Type", "application/json")
	rreq.Header.Set("Authorization", "Bearer tok")
	resp, err := http.DefaultClient.Do(rreq)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("status %d", resp.StatusCode)
	}
	raw := readAll(resp.Body)
	if !strings.Contains(raw, "chat.completion.chunk") || !strings.Contains(raw, "data: [DONE]") {
		t.Fatalf("not valid SSE: %s", raw[:min(len(raw), 200)])
	}
	if !strings.Contains(raw, "longer answer two") {
		t.Fatalf("winner content missing from stream: %s", raw)
	}
}
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
