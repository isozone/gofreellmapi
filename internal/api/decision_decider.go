package api

import (
	"context"
	"encoding/json"
	"time"

	"gofreellmapi/internal/decision"
	"gofreellmapi/internal/provider"
	"gofreellmapi/internal/router"
)

// DecisionDecider returns the router Decider hook for StrategyDecision routing.
// It asks the decision engine which platform:model candidate is best, then
// places that candidate first. On timeout or error it returns the original
// order unchanged (StrategyPicker falls back to smartest ranking).
func (s *Server) DecisionDecider() router.Decider {
	return s.decisionDecider
}

func (s *Server) decisionDecider(ctx context.Context, cands []provider.Provider) []provider.Provider {
	if s.decCl == nil || len(cands) < 2 {
		return cands
	}
	bctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	// Build criteria: one option per candidate, keyed by "platform:model".
	criteria := make(map[string]*string, len(cands))
	for _, c := range cands {
		k := c.Platform() + ":" + c.ModelID()
		v := k
		criteria[k] = &v
	}

	state, _ := json.Marshal(map[string]any{
		"candidates": candsJSON(cands),
	})
	instruction := "Which platform:model candidate is best to serve this request right now? Consider current load, reliability, and capability match."
	instJSON, _ := json.Marshal(instruction)
	req := &decision.Request{
		Model: "auto",
		State: state,
		Questions: map[string]decision.Question{
			"best": {Type: "choice", Instructions: instJSON, Criteria: criteria},
		},
	}

	engines := s.decisionEngines("auto")
	if len(engines) == 0 {
		return cands
	}
	resp, err := s.decCl.Run(bctx, req, engines)
	if err != nil {
		return cands // fall back to smartest order
	}
	ans, ok := resp.Answers["best"]
	if !ok || ans.Choice == nil {
		return cands
	}
	bestKey := *ans.Choice
	// Reorder: put best first, keep the rest in original order.
	out := make([]provider.Provider, 0, len(cands))
	for _, c := range cands {
		if c.Platform()+":"+c.ModelID() == bestKey {
			out = append(out, c)
			break
		}
	}
	for _, c := range cands {
		if c.Platform()+":"+c.ModelID() != bestKey {
			out = append(out, c)
		}
	}
	return out
}

// candsJSON builds [[platform, model], ...] for the decision state payload.
func candsJSON(cands []provider.Provider) [][]string {
	out := make([][]string, len(cands))
	for i, c := range cands {
		out[i] = []string{c.Platform(), c.ModelID()}
	}
	return out
}
