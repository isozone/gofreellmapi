package router

import (
	"context"
	"sync"
	"time"

	"gofreellmapi/internal/provider"
)

// Router turns a request into a provider choice + failover, with a per-provider
// cooldown so a sick upstream is skipped (not hammered) until it recovers. The
// whole walk is bounded by a retry budget so a caller never waits indefinitely.
type Router struct {
	reg         *provider.Registry
	mu          sync.Mutex
	cooldown    map[string]time.Time // platform -> resume time
	firstByte   time.Duration
	retryBudget time.Duration
	attempt     time.Duration
	// capCheck reports whether a key id has exhausted its monthly quota.
	capCheck func(keyID int64) bool
}

func New(reg *provider.Registry, firstByte, retryBudget time.Duration) *Router {
	return &Router{
		reg: reg, cooldown: map[string]time.Time{},
		firstByte: firstByte, retryBudget: retryBudget, attempt: 30 * time.Second,
	}
}

func (rt *Router) available(platform string) bool {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	until, ok := rt.cooldown[platform]
	if !ok {
		return true
	}
	if time.Now().After(until) {
		delete(rt.cooldown, platform)
		return true
	}
	return false
}

// SetAttemptBudget bounds each non-streaming upstream attempt (so one slow model
// cannot consume the whole retry budget, while still allowing a real answer).
func (rt *Router) SetAttemptBudget(d time.Duration) {
	if d > 0 {
		rt.attempt = d
	}
}

// AttemptBudget returns the per-attempt cap for non-streaming calls.
func (rt *Router) AttemptBudget() time.Duration { return rt.attempt }

// SetCapCheck wires a monthly-quota filter so Pick skips over-cap keys.
func (rt *Router) SetCapCheck(fn func(keyID int64) bool) { rt.capCheck = fn }

// IsBenched reports whether a platform is currently in its cooldown window.
func (rt *Router) IsBenched(platform string) bool { return !rt.available(platform) }

// Bench marks a provider unhealthy for a window (transient errors, timeouts).
func (rt *Router) Bench(platform string, for_ time.Duration) {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	rt.cooldown[platform] = time.Now().Add(for_)
}

// Unbench clears a platform's cooldown (operator "check-in" / recovery).
func (rt *Router) Unbench(platform string) {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	delete(rt.cooldown, platform)
}

// CooldownRemaining returns how long a platform is still benched (0 if free).
func (rt *Router) CooldownRemaining(platform string) time.Duration {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	until, ok := rt.cooldown[platform]
	if !ok {
		return 0
	}
	if d := time.Until(until); d > 0 {
		return d
	}
	return 0
}

// BenchSnapshot returns platform -> remaining cooldown for currently benched platforms.
func (rt *Router) BenchSnapshot() map[string]float64 {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	out := map[string]float64{}
	now := time.Now()
	for p, until := range rt.cooldown {
		if d := time.Until(until); d > 0 {
			out[p] = d.Seconds()
		} else {
			_ = now
		}
	}
	return out
}

// Pick returns the first non-benched candidate for the requested model.
func (rt *Router) Pick(modelID string) []provider.Provider {
	var out []provider.Provider
	for _, p := range rt.reg.Candidates(modelID) {
		if !rt.available(p.Platform()) {
			continue
		}
		if rt.capCheck != nil && rt.capCheck(p.KeyID()) {
			continue // key hit its monthly request/token cap
		}
		out = append(out, p)
	}
	return out
}

// FirstByteBudget exposes the per-attempt first-byte cap to the API layer.
func (rt *Router) FirstByteBudget() time.Duration { return rt.firstByte }

// WithRetryBudget wraps a request context with the total failover budget so a
// stalled chain can never exceed it (the fix we tuned on the Node build).
func (rt *Router) WithRetryBudget(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, rt.retryBudget)
}
