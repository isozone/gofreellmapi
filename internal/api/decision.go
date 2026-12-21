package api

import (
	"encoding/json"
	"io"
	"net/http"
	"time"

	"gofreellmapi/internal/decision"
	"gofreellmapi/internal/store"
)

// SetDecision enables POST /v1/decisions.
func (s *Server) SetDecision(c *decision.Client) { s.decCl = c }

// POST /v1/decisions — typed choice/noul/score questions over halx/aisense.
func (s *Server) v1decisions(w http.ResponseWriter, r *http.Request) {
	if s.decCl == nil {
		writeErr(w, http.StatusNotImplemented, "decisions not configured")
		return
	}
	var in decision.Request
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err := json.Unmarshal(raw, &in); err != nil || (len(in.Questions) == 0 && len(in.Fields) == 0) {
		writeErr(w, http.StatusBadRequest, "questions or fields are required")
		return
	}
	engines := s.decisionEngines(in.Model)
	if len(engines) == 0 {
		writeErr(w, http.StatusServiceUnavailable, "no decision engines configured (sync a catalog with halx/aisense decision models)")
		return
	}
	start := time.Now()
	// Fields present => extraction mode (cloudflare Clairic); else typed questions.
	if len(in.Fields) > 0 {
		xresp, err := s.decCl.Extract(r.Context(), &in, engines)
		if err != nil {
			_ = s.st.LogRequest(store.RequestLog{ModelID: in.Model, Status: "error", Error: "extract: " + err.Error(), LatencyMS: time.Since(start).Milliseconds()})
			writeErr(w, http.StatusBadGateway, err.Error())
			return
		}
		_ = s.st.LogRequest(store.RequestLog{ModelID: xresp.Model, Status: "ok", Input: xresp.Usage.InputTokens, LatencyMS: time.Since(start).Milliseconds()})
		writeJSON(w, http.StatusOK, xresp)
		return
	}
	resp, err := s.decCl.Run(r.Context(), &in, engines)
	if err != nil {
		_ = s.st.LogRequest(store.RequestLog{ModelID: in.Model, Status: "error", Error: "decision: " + err.Error(), LatencyMS: time.Since(start).Milliseconds()})
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	_ = s.st.LogRequest(store.RequestLog{ModelID: resp.Model, Status: "ok", Input: resp.Usage.InputTokens, Output: resp.Usage.OutputTokens, LatencyMS: time.Since(start).Milliseconds()})
	writeJSON(w, http.StatusOK, resp)
}

// decisionEngines lists enabled media_models(decision) rows for the supported
// platforms (halx/aisense) in priority order. model filters to one, if given.
func (s *Server) decisionEngines(model string) []decision.Engine {
	rows, _ := s.st.ListEnabledMedia("decision")
	var out []decision.Engine
	seen := map[string]bool{}
	for _, row := range rows {
		if row.Platform != "halx" && row.Platform != "aisense" && row.Platform != "cloudflare" {
			continue
		}
		if model != "" && model != "auto" && row.ModelID != model {
			continue
		}
		k := row.Platform + ":" + row.ModelID
		if seen[k] {
			continue
		}
		seen[k] = true
		key := ""
		if keys, _ := s.st.ListKeys(row.Platform); len(keys) > 0 {
			if plain, err := s.st.DecryptKey(keys[0].ID); err == nil {
				key = plain
			}
		}
		out = append(out, decision.Engine{Platform: row.Platform, ModelID: row.ModelID, Key: key})
	}
	return out
}
