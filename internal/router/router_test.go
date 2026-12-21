package router

import (
	"context"
	"testing"
	"time"

	"gofreellmapi/internal/provider"
)

type stub struct {
	platform string
	model    string
	keyID    int64
}

func (s stub) Platform() string { return s.platform }
func (s stub) ModelID() string  { return s.model }
func (s stub) KeyID() int64     { return s.keyID }
func (s stub) Chat(context.Context, *provider.ChatRequest) (*provider.ChatResponse, error) {
	return nil, nil
}
func (s stub) Stream(context.Context, *provider.ChatRequest, func(string) error) error { return nil }

func TestPickSkipsOverCapKeys(t *testing.T) {
	reg := provider.NewRegistry()
	reg.Add(stub{"agnes", "m1", 10}) // healthy, no cap
	reg.Add(stub{"groq", "m1", 11})  // over cap
	reg.Add(stub{"openrouter", "m1", 12})
	rt := New(reg, 0, 0)
	rt.SetCapCheck(func(id int64) bool { return id == 11 }) // only key 11 is capped
	got := rt.Pick("m1")
	if len(got) != 2 {
		t.Fatalf("want 2 candidates (cap skips 11), got %d", len(got))
	}
	for _, p := range got {
		if p.KeyID() == 11 {
			t.Fatal("over-cap key 11 leaked into Pick")
		}
	}
}

func TestUnbenchClearsCooldown(t *testing.T) {
	reg := provider.NewRegistry()
	rt := New(reg, time.Second, time.Second)
	rt.Bench("agnes", time.Minute)
	if !rt.IsBenched("agnes") {
		t.Fatal("should be benched")
	}
	if rt.CooldownRemaining("agnes") <= 0 {
		t.Fatal("cooldown remaining should be positive")
	}
	rt.Unbench("agnes")
	if rt.IsBenched("agnes") {
		t.Fatal("unbench should clear cooldown")
	}
	if len(rt.BenchSnapshot()) != 0 {
		t.Fatal("snapshot should be empty after unbench")
	}
}
