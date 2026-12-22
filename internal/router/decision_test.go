package router

import (
	"context"
	"testing"

	"gofreellmapi/internal/provider"
)

// TestStrategyDecision_WithDecider verifies that when a decider is installed,
// StrategyDecision routing delegates to it.
func TestStrategyDecision_WithDecider(t *testing.T) {
	stats := NewRouterStats()
	p := NewStrategyPicker(StrategyDecision, stats, nil)

	cands := []provider.Provider{
		stickyTestProvider{"plata", "m1"},
		stickyTestProvider{"platb", "m1"},
	}

	// Decider that reverses the order — proves the decider output is used.
	var gotCtx context.Context
	p.SetDecider(func(ctx context.Context, in []provider.Provider) []provider.Provider {
		gotCtx = ctx
		out := make([]provider.Provider, len(in))
		copy(out, in)
		// reverse
		for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
		return out
	})

	res := p.PickCtx(context.Background(), cands)
	if res[0].Platform() != "platb" {
		t.Fatalf("decider should have put platb first, got %s", res[0].Platform())
	}
	if gotCtx == nil {
		t.Fatal("ctx was not threaded into the decider")
	}
}

// TestStrategyDecision_NoDecider verifies that without a decider installed,
// StrategyDecision falls back to smartest ordering (no model meta -> stable order).
func TestStrategyDecision_NoDecider(t *testing.T) {
	stats := NewRouterStats()
	p := NewStrategyPicker(StrategyDecision, stats, nil)
	// No decider set.
	cands := []provider.Provider{
		stickyTestProvider{"plata", "m1"},
		stickyTestProvider{"platb", "m1"},
	}
	res := p.Pick(cands)
	// Without modelMeta and without a decider, smartest falls back to
	// stable registration order (equal ranks -> original order preserved).
	if res[0].Platform() != "plata" || res[1].Platform() != "platb" {
		t.Fatalf("want stable order [plata platb], got [%s %s]", res[0].Platform(), res[1].Platform())
	}
}
