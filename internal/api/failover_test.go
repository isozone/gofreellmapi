package api

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"gofreellmapi/internal/auth"
	"gofreellmapi/internal/provider"
	"gofreellmapi/internal/router"
	"gofreellmapi/internal/store"
)

type hangProvider struct{ platform, model string }

func (h hangProvider) Platform() string { return h.platform }
func (h hangProvider) ModelID() string  { return h.model }
func (h hangProvider) KeyID() int64     { return 0 }
func (h hangProvider) Chat(ctx context.Context, req *provider.ChatRequest) (*provider.ChatResponse, error) {
	<-ctx.Done() // never returns until the per-attempt budget expires
	return nil, ctx.Err()
}
func (h hangProvider) Stream(ctx context.Context, req *provider.ChatRequest, onChunk func(string) error) error {
	<-ctx.Done()
	return ctx.Err()
}

type okProvider struct{ platform, model string }

func (o okProvider) Platform() string { return o.platform }
func (o okProvider) ModelID() string  { return o.model }
func (o okProvider) KeyID() int64     { return 0 }
func (o okProvider) Chat(context.Context, *provider.ChatRequest) (*provider.ChatResponse, error) {
	return &provider.ChatResponse{Choices: []provider.ChatChoice{{Message: provider.ChatMessage{Role: "assistant", Content: "OK"}}}}, nil
}
func (o okProvider) Stream(context.Context, *provider.ChatRequest, func(string) error) error {
	return nil
}

// nonStream must abandon a hanging first provider at the first-byte budget and
// succeed on the next, instead of consuming the whole retry budget and 502-ing.
func TestNonStreamFailsOverPastHangingProvider(t *testing.T) {
	k := make([]byte, 32)
	st, _ := store.Open(t.TempDir()+"/f.db", k)
	defer st.DB.Close()
	reg := provider.NewRegistry()
	reg.Add(hangProvider{"slow", "m1"})                       // top of the chain, hangs
	reg.Add(okProvider{"fast", "m1"})                         // fallback
	rt := router.New(reg, 80*time.Millisecond, 3*time.Second) // short per-attempt, ample total
	rt.SetAttemptBudget(80 * time.Millisecond)                // abandon the hanging provider fast
	srv := New(reg, rt, st, auth.NewSessions(time.Hour), "tok")

	ctx, cancel := rt.WithRetryBudget(context.Background())
	defer cancel()
	rec := httptest.NewRecorder()
	cands := rt.Pick("m1")
	if len(cands) != 2 {
		t.Fatalf("want 2 candidates, got %d", len(cands))
	}
	start := time.Now()
	srv.nonStream(ctx, rec, cands, &provider.ChatRequest{Model: "m1"}, "")
	elapsed := time.Since(start)

	if rec.Code != 200 {
		t.Fatalf("status=%d body=%s (should fail over to fast provider)", rec.Code, rec.Body.String())
	}
	if via := rec.Header().Get("X-Routed-Via"); via != "fast/m1" {
		t.Fatalf("routed via %q want fast/m1", via)
	}
	if elapsed > time.Second {
		t.Fatalf("failover too slow: %v (per-attempt budget not enforced)", elapsed)
	}
}

func TestWithModelSubstitutesForAuto(t *testing.T) {
	req := &provider.ChatRequest{Model: "auto", Messages: []provider.ChatMessage{{Role: "user", Content: "hi"}}}
	got := withModel(req, "agnes-2.5-flash")
	if got.Model != "agnes-2.5-flash" {
		t.Fatalf("auto not substituted: %q", got.Model)
	}
	if req.Model != "auto" {
		t.Fatalf("original mutated: %q", req.Model)
	}
	// same model -> no copy, returns original
	same := withModel(req, "auto")
	if same != req {
		t.Fatal("expected same pointer when model unchanged")
	}
}
