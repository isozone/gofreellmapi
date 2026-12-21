package api

import (
	"encoding/json"
	"io"
	"net/http"
	"time"

	"gofreellmapi/internal/search"
	"gofreellmapi/internal/store"
)

// SetSearch enables POST /v1/search using the given client.
func (s *Server) SetSearch(c *search.Client) { s.searchCl = c }

// POST /v1/search — route a query through configured search engines.
func (s *Server) v1search(w http.ResponseWriter, r *http.Request) {
	if s.searchCl == nil {
		writeErr(w, http.StatusNotImplemented, "search not configured")
		return
	}
	var in struct {
		Query      string `json:"query"`
		MaxResults int    `json:"max_results"`
		Engine     string `json:"engine"`
	}
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err := json.Unmarshal(raw, &in); err != nil || in.Query == "" {
		writeErr(w, http.StatusBadRequest, "query is required")
		return
	}
	engines := s.searchEngines(in.Engine)
	if len(engines) == 0 {
		writeErr(w, http.StatusServiceUnavailable, "no search engines configured (sync a catalog with search engines and/or add platform keys)")
		return
	}
	start := time.Now()
	resp, err := s.searchCl.Run(r.Context(), in.Query, in.MaxResults, engines)
	if err != nil {
		_ = s.st.LogRequest(store.RequestLog{ModelID: in.Query, Status: "error", Error: "search: " + err.Error(), LatencyMS: time.Since(start).Milliseconds()})
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	_ = s.st.LogRequest(store.RequestLog{Platform: resp.Engine, ModelID: "search", Status: "ok", LatencyMS: time.Since(start).Milliseconds()})
	writeJSON(w, http.StatusOK, resp)
}

// supportedEngine lists the search platforms Go has an adapter for.
func supportedEngine(p string) bool {
	switch p {
	case "parallel", "keenable", "tavily", "brave", "exa", "firecrawl", "linkup", "serpsearch", "outcrawl", "tinyfish":
		return true
	}
	return false
}

// searchEngines lists enabled media_models(search) rows in priority order and
// resolves one credential per platform (empty = anonymous).
func (s *Server) searchEngines(filter string) []search.Engine {
	rows, _ := s.st.ListEnabledMedia("search")
	seen := map[string]bool{}
	var out []search.Engine
	for _, row := range rows {
		if !supportedEngine(row.Platform) {
			continue
		}
		if filter != "" && row.Platform != filter {
			continue
		}
		if seen[row.Platform] {
			continue
		}
		seen[row.Platform] = true
		key := ""
		if keys, _ := s.st.ListKeys(row.Platform); len(keys) > 0 {
			if plain, err := s.st.DecryptKey(keys[0].ID); err == nil {
				key = plain
			}
		}
		out = append(out, search.Engine{Platform: row.Platform, Key: key})
	}
	return out
}
