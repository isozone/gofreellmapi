package router

import (
	"context"
	"strings"
	"sync"
	"time"

	"gofreellmapi/internal/provider"
)

// Router turns a request into a provider choice + failover, with a per-provider
// cooldown so a sick upstream is skipped until it recovers. The whole walk is
// bounded by a retry budget so a caller never waits indefinitely.
type Router struct {
	reg             *provider.Registry
	mu              sync.Mutex
	cooldown        map[string]time.Time // platform -> resume time
	firstByte       time.Duration
	retryBudget     time.Duration
	attempt         time.Duration
	capCheck        func(keyID int64) bool
	stats           *RouterStats
	picker          *StrategyPicker
	MetaLookup      func(platform, modelID string) ModelMeta
	stickyMu        sync.Mutex
	sticky          map[string]string // sessionID -> platform
	stickyCap       int
	profileResolver func(profile string) map[string]bool
}

func New(reg *provider.Registry, firstByte, retryBudget time.Duration) *Router {
	rt := &Router{
		reg: reg, cooldown: map[string]time.Time{},
		firstByte: firstByte, retryBudget: retryBudget, attempt: 30 * time.Second,
		sticky: map[string]string{}, stickyCap: 1024,
	}
	rt.stats = NewRouterStats()
	rt.picker = NewStrategyPicker(StrategyPriority, rt.stats, nil)
	return rt
}

func (rt *Router) SetRouterStats(s *RouterStats) {
	rt.stats = s
	rt.picker.stats = s
}

func (rt *Router) SetStrategy(s Strategy) { rt.picker.SetStrategy(s) }

// SetDecider installs the decision-engine hook so StrategyDecision routing can
// consult an external model. Falls back to smartest when unset or on error.
func (rt *Router) SetDecider(d Decider) { rt.picker.SetDecider(d) }

func (rt *Router) Strategy() Strategy { return rt.picker.Strategy() }

func (rt *Router) SetStrategyPicker(p *StrategyPicker) {
	rt.picker = p
}

// SetModelMetaLookup installs a fresh intelligence-rank closure on the active picker.
func (rt *Router) SetModelMetaLookup(fn func(platform, modelID string) ModelMeta) {
	rt.MetaLookup = fn
	if rt.picker != nil {
		rt.picker.SetModelMeta(fn)
	}
}

func (rt *Router) SetProfileResolver(fn func(profile string) map[string]bool) {
	rt.profileResolver = fn
}

func (rt *Router) SetStickyCap(n int) {
	if n > 0 {
		rt.stickyCap = n
	}
}

func (rt *Router) BindSticky(sessionID, platform string) {
	if sessionID == "" {
		return
	}
	rt.stickyMu.Lock()
	defer rt.stickyMu.Unlock()
	if len(rt.sticky) >= rt.stickyCap {
		for k := range rt.sticky {
			delete(rt.sticky, k)
			break
		}
	}
	rt.sticky[sessionID] = platform
}

func (rt *Router) StickyPlatform(sessionID string) string {
	if sessionID == "" {
		return ""
	}
	rt.stickyMu.Lock()
	defer rt.stickyMu.Unlock()
	return rt.sticky[sessionID]
}

func (rt *Router) ClearSticky(sessionID string) {
	rt.stickyMu.Lock()
	defer rt.stickyMu.Unlock()
	delete(rt.sticky, sessionID)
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

func (rt *Router) SetAttemptBudget(d time.Duration) {
	if d > 0 {
		rt.attempt = d
	}
}

func (rt *Router) AttemptBudget() time.Duration { return rt.attempt }

func (rt *Router) SetCapCheck(fn func(keyID int64) bool) { rt.capCheck = fn }

func (rt *Router) IsBenched(platform string) bool {
	return !rt.available(platform)
}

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

// Unbench clears the cooldown for a platform so it can serve immediately again.
func (rt *Router) Unbench(platform string) {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	delete(rt.cooldown, platform)
}

func (rt *Router) Bench(platform string, d time.Duration) {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	until := time.Now().Add(d)
	if cur, ok := rt.cooldown[platform]; ok && cur.After(until) {
		return
	}
	rt.cooldown[platform] = until
}

// Pick returns the ordered list of providers for model, filtered by cooldown and
// monthly cap. Strategy ordering is applied via the active StrategyPicker.
//
// Special model values:
//   - empty or auto : every provider in registration order
//   - auto:<profile> : only providers whose platform:model is in the profile
//   - any other value : exact match on model id
func (rt *Router) Pick(model string) []provider.Provider {
	return rt.PickForSession(model, "")
}

// PickCtx returns the ordered provider list for model, threading ctx into
// the decision strategy when it is active.
func (rt *Router) PickCtx(ctx context.Context, model string) []provider.Provider {
	return rt.PickForSessionCtx(ctx, model, "")
}

// PickForSession is like Pick but applies sticky-session preference.
func (rt *Router) PickForSession(model, sessionID string) []provider.Provider {
	return rt.PickForSessionCtx(context.Background(), model, sessionID)
}

// PickForSessionCtx is like PickForSession but threads the request context
// into the StrategyDecision decider.
func (rt *Router) PickForSessionCtx(ctx context.Context, model, sessionID string) []provider.Provider {
	cands := rt.candidates(model)
	if len(cands) == 0 {
		return nil
	}
	cands = rt.picker.PickCtx(ctx, cands)
	// Filter out benched + over-cap keys.
	out := cands[:0]
	for _, p := range cands {
		if !rt.available(p.Platform()) {
			continue
		}
		if rt.capCheck != nil && p.KeyID() > 0 && rt.capCheck(p.KeyID()) {
			continue
		}
		out = append(out, p)
	}
	// Sticky preference: move the sticky platform to the front if present.
	if sessionID != "" {
		stickyPlat := rt.StickyPlatform(sessionID)
		if stickyPlat != "" {
			for i, p := range out {
				if p.Platform() == stickyPlat {
					// Remove p from position i, prepend it to the front.
					out = append(out[:i], out[i+1:]...)
					out = append([]provider.Provider{p}, out...)
					break
				}
			}
		}
	}
	return out
}

func (rt *Router) candidates(model string) []provider.Provider {
	if model == "" || model == "auto" {
		return rt.reg.Candidates(model)
	}
	// auto:<profile>
	if strings.HasPrefix(model, "auto:") {
		profile := strings.TrimPrefix(model, "auto:")
		if rt.profileResolver != nil {
			allowed := rt.profileResolver(profile)
			if allowed != nil {
				all := rt.reg.All()
				out := make([]provider.Provider, 0, len(all))
				for _, p := range all {
					key := p.Platform() + ":" + p.ModelID()
					if allowed[key] {
						out = append(out, p)
					}
				}
				return out
			}
		}
		// Unknown profile or no resolver: fall back to all.
		return rt.reg.Candidates("")
	}
	// Exact model match.
	return rt.reg.Candidates(model)
}

func (rt *Router) RecordSuccess(platform string, latencyMS int64) {
	if rt.stats != nil {
		rt.stats.RecordSuccess(platform, latencyMS)
	}
}

func (rt *Router) RecordFailure(platform string) {
	if rt.stats != nil {
		rt.stats.RecordFailure(platform)
	}
}

func (rt *Router) Stats() *RouterStats {
	return rt.stats
}

func (rt *Router) FirstByteBudget() time.Duration { return rt.firstByte }

func (rt *Router) WithRetryBudget(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, rt.retryBudget)
}
