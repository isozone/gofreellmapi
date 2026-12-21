package api

import (
	"encoding/json"
	"net/http"
)

// GET /api/fallback — unified models with their ordered provider fallback chains.
func (s *Server) fallbackList(w http.ResponseWriter, r *http.Request) {
	chains, err := s.st.ListChatChains()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	type prov struct {
		ID       int64  `json:"id"`
		Platform string `json:"platform"`
		Priority int    `json:"priority"`
		Enabled  bool   `json:"enabled"`
		Source   string `json:"source"`
		Rank     int    `json:"rank"`
	}
	type group struct {
		ModelID   string `json:"model_id"`
		Providers []prov `json:"providers"`
	}
	var out []group
	var cur *group
	for _, c := range chains {
		if cur == nil || cur.ModelID != c.ModelID {
			out = append(out, group{ModelID: c.ModelID})
			cur = &out[len(out)-1]
		}
		cur.Providers = append(cur.Providers, prov{c.ID, c.Platform, c.Priority, c.Enabled, c.Source, c.IntelligenceRank})
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": out})
}

// PUT /api/fallback — persist provider order + enabled per unified model.
func (s *Server) fallbackSave(w http.ResponseWriter, r *http.Request) {
	var in []struct {
		ModelID   string `json:"model_id"`
		Providers []struct {
			ID      int64 `json:"id"`
			Enabled bool  `json:"enabled"`
		} `json:"providers"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	updated := 0
	for _, g := range in {
		for i, p := range g.Providers {
			if err := s.st.SetModelFallback(p.ID, i, p.Enabled); err == nil {
				updated++
			}
		}
	}
	s.reloadNow()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "updated": updated})
}
