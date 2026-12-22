package router

import (
	"context"
	"testing"
	"time"

	"gofreellmapi/internal/provider"
)

// stickyTestProvider is a minimal provider for sticky tests.
type stickyTestProvider struct{ platform, model string }

func (p stickyTestProvider) Platform() string { return p.platform }
func (p stickyTestProvider) ModelID() string  { return p.model }
func (p stickyTestProvider) KeyID() int64     { return 0 }
func (p stickyTestProvider) Chat(ctx context.Context, req *provider.ChatRequest) (*provider.ChatResponse, error) {
	return nil, nil
}
func (p stickyTestProvider) Stream(ctx context.Context, req *provider.ChatRequest, onChunk func(string) error) error {
	return nil
}

// TestStickyFallback_BenchedPlatform verifies that when the sticky-bound platform is
// benched, PickForSession falls back to strategy scoring and returns other candidates.
func TestStickyFallback_BenchedPlatform(t *testing.T) {
	reg := provider.NewRegistry()
	reg.Add(stickyTestProvider{"plata", "m1"})
	reg.Add(stickyTestProvider{"platb", "m1"})
	reg.Add(stickyTestProvider{"platch", "m1"})
	rt := New(reg, 5*time.Second, 30*time.Second)

	// Bind session to plata.
	rt.BindSticky("sess1", "plata")
	if got := rt.StickyPlatform("sess1"); got != "plata" {
		t.Fatalf("sticky platform = %q, want plata", got)
	}

	// Bench plata — sticky should fall back to strategy scoring.
	rt.Bench("plata", 60*time.Second)
	if !rt.IsBenched("plata") {
		t.Fatal("plata should be benched")
	}

	// PickForSession should still return candidates (platb + platch), not empty.
	cands := rt.PickForSession("m1", "sess1")
	if len(cands) == 0 {
		t.Fatal("expected fallback candidates when sticky platform is benched")
	}

	// The first candidate should NOT be plata.
	for i, p := range cands {
		if p.Platform() == "plata" {
			t.Fatalf("candidate[%d] is benched platform plata; should have been filtered out", i)
		}
	}

	// Verify the sticky binding still points to plata (it is not cleared on bench).
	if got := rt.StickyPlatform("sess1"); got != "plata" {
		t.Fatalf("sticky binding should persist even when benched, got %q", got)
	}
}

// TestStickyFallback_UnbenchRestores verifies that after unbench, the sticky
// platform is preferred again (moved to front).
func TestStickyFallback_UnbenchRestores(t *testing.T) {
	reg := provider.NewRegistry()
	reg.Add(stickyTestProvider{"plata", "m1"})
	reg.Add(stickyTestProvider{"platb", "m1"})
	rt := New(reg, 5*time.Second, 30*time.Second)

	rt.BindSticky("sess2", "plata")
	rt.Bench("plata", 60*time.Second)

	// While benched: plata is filtered out, platb is first.
	cands := rt.PickForSession("m1", "sess2")
	if len(cands) != 1 || cands[0].Platform() != "platb" {
		t.Fatalf("while benched: want [platb], got %v", platforms(cands))
	}

	// Unbench: plata should be preferred (moved to front).
	rt.Unbench("plata")
	cands = rt.PickForSession("m1", "sess2")
	if len(cands) != 2 || cands[0].Platform() != "plata" {
		t.Fatalf("after unbench: want plata first, got %v", platforms(cands))
	}
}

// TestClearSticky verifies that ClearSticky removes the binding.
func TestClearSticky(t *testing.T) {
	reg := provider.NewRegistry()
	reg.Add(stickyTestProvider{"plata", "m1"})
	rt := New(reg, 5*time.Second, 30*time.Second)

	rt.BindSticky("sess3", "plata")
	if rt.StickyPlatform("sess3") != "plata" {
		t.Fatal("expected sticky binding")
	}
	rt.ClearSticky("sess3")
	if rt.StickyPlatform("sess3") != "" {
		t.Fatal("sticky binding should be cleared")
	}
}

func platforms(cands []provider.Provider) []string {
	out := make([]string, len(cands))
	for i, c := range cands {
		out[i] = c.Platform()
	}
	return out
}
