package provider

import "sync"

// Registry holds the configured providers. Concurrency-safe: reads on the hot
// path, writes only at startup / config reload.
type Registry struct {
	mu       sync.RWMutex
	byModel  map[string][]Provider // modelID -> providers (fallback order)
	order    []Provider            // all providers in registration order (rank-desc, priority-asc)
	platform map[string]Provider
}

func NewRegistry() *Registry {
	return &Registry{byModel: map[string][]Provider{}, platform: map[string]Provider{}}
}

func (r *Registry) Add(p Provider) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.byModel[p.ModelID()] = append(r.byModel[p.ModelID()], p)
	r.order = append(r.order, p)
	r.platform[p.Platform()] = p
}

// Candidates returns providers that can serve modelID, in fallback order.
// Empty modelID / "auto" returns every provider in registration order — which
// buildRegistry establishes as intelligence_rank descending (strongest model
// group first) and, within a group, fallback priority ascending. So "auto"
// prefers the strongest models deterministically instead of map-random.
func (r *Registry) Candidates(modelID string) []Provider {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if modelID == "" || modelID == "auto" {
		all := make([]Provider, len(r.order))
		copy(all, r.order)
		return all
	}
	return r.byModel[modelID]
}

func (r *Registry) Models() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]string, 0, len(r.byModel))
	for m := range r.byModel {
		out = append(out, m)
	}
	return out
}

// All returns every registered provider (used to select by capability, e.g. the
// media endpoints, where routing is by modality not model id).
func (r *Registry) All() []Provider {
	r.mu.RLock()
	defer r.mu.RUnlock()
	all := make([]Provider, len(r.order))
	copy(all, r.order)
	return all
}

func (r *Registry) Count() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.platform)
}

// Clear empties the registry (used before a config reload rebuilds it).
func (r *Registry) Clear() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.byModel = map[string][]Provider{}
	r.order = nil
	r.platform = map[string]Provider{}
}
