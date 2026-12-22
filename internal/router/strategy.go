package router

import (
	"context"
	"sort"
	"sync"

	"gofreellmapi/internal/provider"
)

// Strategy is one of the seven routing strategies.
type Strategy string

const (
	StrategyPriority Strategy = "priority"
	StrategyBalanced Strategy = "balanced"
	StrategySmartest Strategy = "smartest"
	StrategyFastest  Strategy = "fastest"
	StrategyReliable Strategy = "reliable"
	StrategyCustom   Strategy = "custom"
	StrategyDecision Strategy = "decision"
)

// RouterStats tracks per-platform routing metrics for strategy scoring.
type RouterStats struct {
	mu           sync.Mutex
	reqCount     map[string]int64
	failCount    map[string]int64
	totalLatency map[string]int64
}

func NewRouterStats() *RouterStats {
	return &RouterStats{
		reqCount:     map[string]int64{},
		failCount:    map[string]int64{},
		totalLatency: map[string]int64{},
	}
}

func (s *RouterStats) RecordSuccess(platform string, latencyMS int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reqCount[platform]++
	s.totalLatency[platform] += latencyMS
}

func (s *RouterStats) RecordFailure(platform string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reqCount[platform]++
	s.failCount[platform]++
}

func (s *RouterStats) AvgLatency(platform string) float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := s.reqCount[platform]
	if n == 0 {
		return 0
	}
	return float64(s.totalLatency[platform]) / float64(n)
}

func (s *RouterStats) FailureRate(platform string) float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := s.reqCount[platform]
	if n == 0 {
		return 0
	}
	return float64(s.failCount[platform]) / float64(n)
}

func (s *RouterStats) RequestCount(platform string) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reqCount[platform]
}

// ModelMeta carries the intelligence rank for a provider's model.
type ModelMeta struct {
	IntelligenceRank int
}

// StrategyPicker picks the best provider from a candidate list using the
// configured strategy. The Registry's Candidates() already returns a sensible
// order; the strategy reorders that list.
// Decider is the StrategyDecision hook: given the current request context and
// the candidate list, it returns the candidates in the order the decision
// engine prefers. It must be non-blocking-safe (use a bounded timeout) and
// fall back to a sensible order on error.
type Decider func(ctx context.Context, candidates []provider.Provider) []provider.Provider

type StrategyPicker struct {
	strategy  Strategy
	stats     *RouterStats
	modelMeta func(platform, modelID string) ModelMeta
	custom    func(p provider.Provider, stats *RouterStats) float64
	decider   Decider
}

func NewStrategyPicker(strategy Strategy, stats *RouterStats, modelMeta func(string, string) ModelMeta) *StrategyPicker {
	return &StrategyPicker{strategy: strategy, stats: stats, modelMeta: modelMeta}
}

func (sp *StrategyPicker) SetCustomScore(fn func(p provider.Provider, stats *RouterStats) float64) {
	sp.custom = fn
}

// SetDecider installs the decision-engine hook for the StrategyDecision routing
// strategy. When no decider is set, StrategyDecision falls back to StrategySmartest.
func (sp *StrategyPicker) SetDecider(d Decider) {
	sp.decider = d
}

// SetModelMeta replaces the intelligence-rank lookup used by the smartest/fastest
// strategies. Call after a registry reload so rank changes take effect live.
func (sp *StrategyPicker) SetModelMeta(fn func(platform, modelID string) ModelMeta) {
	sp.modelMeta = fn
}

func (sp *StrategyPicker) Strategy() Strategy { return sp.strategy }

func (sp *StrategyPicker) SetStrategy(s Strategy) { sp.strategy = s }

// Pick reorders candidates according to the configured strategy.
func (sp *StrategyPicker) Pick(candidates []provider.Provider) []provider.Provider {
	return sp.PickCtx(context.Background(), candidates)
}

// PickCtx is like Pick but threads the request context into the decision
// engine for StrategyDecision routing.
func (sp *StrategyPicker) PickCtx(ctx context.Context, candidates []provider.Provider) []provider.Provider {
	if len(candidates) <= 1 {
		return candidates
	}
	out := make([]provider.Provider, len(candidates))
	copy(out, candidates)

	switch sp.strategy {
	case StrategyPriority:
		return out

	case StrategyBalanced:
		sort.SliceStable(out, func(i, j int) bool {
			return sp.stats.RequestCount(out[i].Platform()) < sp.stats.RequestCount(out[j].Platform())
		})
		return out

	case StrategySmartest:
		sort.SliceStable(out, func(i, j int) bool {
			return sp.intel(out[i]) > sp.intel(out[j])
		})
		return out

	case StrategyFastest:
		sort.SliceStable(out, func(i, j int) bool {
			li, lj := sp.stats.AvgLatency(out[i].Platform()), sp.stats.AvgLatency(out[j].Platform())
			if li == 0 && lj == 0 {
				return out[i].Platform() < out[j].Platform()
			}
			if li == 0 {
				return false
			}
			if lj == 0 {
				return true
			}
			return li < lj
		})
		return out

	case StrategyReliable:
		sort.SliceStable(out, func(i, j int) bool {
			return sp.stats.FailureRate(out[i].Platform()) < sp.stats.FailureRate(out[j].Platform())
		})
		return out

	case StrategyCustom:
		if sp.custom != nil {
			type scored struct {
				p provider.Provider
				s float64
			}
			items := make([]scored, len(out))
			for i, p := range out {
				items[i] = scored{p, sp.custom(p, sp.stats)}
			}
			sort.SliceStable(items, func(i, j int) bool {
				return items[i].s > items[j].s
			})
			result := make([]provider.Provider, len(items))
			for i, it := range items {
				result[i] = it.p
			}
			return result
		}
		return sp.pickStrategy(StrategySmartest, out)

	case StrategyDecision:
		if sp.decider != nil {
			return sp.decider(ctx, out)
		}
		// No decider configured: fall back to smartest ordering.
		return sp.pickStrategy(StrategySmartest, out)
	}
	return out
}

func (sp *StrategyPicker) pickStrategy(s Strategy, candidates []provider.Provider) []provider.Provider {
	return sp.pickStrategyCtx(context.Background(), s, candidates)
}

func (sp *StrategyPicker) pickStrategyCtx(ctx context.Context, s Strategy, candidates []provider.Provider) []provider.Provider {
	if len(candidates) <= 1 {
		return candidates
	}
	out := make([]provider.Provider, len(candidates))
	copy(out, candidates)
	orig := sp.strategy
	sp.strategy = s
	defer func() { sp.strategy = orig }()
	return sp.PickCtx(ctx, out)
}

func (sp *StrategyPicker) intel(p provider.Provider) int {
	if sp.modelMeta == nil {
		return 0
	}
	return sp.modelMeta(p.Platform(), p.ModelID()).IntelligenceRank
}
