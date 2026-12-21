package provider

import (
	"context"
	"testing"
)

type stubProv struct{ platform, model string }

func (s stubProv) Platform() string                                               { return s.platform }
func (s stubProv) ModelID() string                                                { return s.model }
func (s stubProv) KeyID() int64                                                   { return 0 }
func (s stubProv) Chat(context.Context, *ChatRequest) (*ChatResponse, error)      { return nil, nil }
func (s stubProv) Stream(context.Context, *ChatRequest, func(string) error) error { return nil }

// Candidates("auto") must preserve registration order (buildRegistry adds
// strongest rank first), not map-random order.
func TestCandidatesAutoPreservesOrder(t *testing.T) {
	r := NewRegistry()
	r.Add(stubProv{"strong", "m-strong"})
	r.Add(stubProv{"mid", "m-mid"})
	r.Add(stubProv{"weak", "m-weak"})
	for i := 0; i < 5; i++ {
		got := r.Candidates("auto")
		if len(got) != 3 {
			t.Fatalf("want 3, got %d", len(got))
		}
		if got[0].ModelID() != "m-strong" || got[1].ModelID() != "m-mid" || got[2].ModelID() != "m-weak" {
			t.Fatalf("auto order not preserved: %v %v %v", got[0].ModelID(), got[1].ModelID(), got[2].ModelID())
		}
	}
	// returned slice is a copy; mutating it must not affect registry
	cp := r.Candidates("auto")
	cp[0] = stubProv{"x", "y"}
	if r.Candidates("auto")[0].ModelID() != "m-strong" {
		t.Fatal("Candidates returned a live slice, not a copy")
	}
	// explicit model still scoped
	if len(r.Candidates("m-mid")) != 1 {
		t.Fatal("explicit model should return only its group")
	}
}
