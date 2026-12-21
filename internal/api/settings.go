package api

import (
	"encoding/json"
	"net/http"
)

// GET /api/settings — admin view of runtime config + inventory.
func (s *Server) settingsGet(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{
		"cache_enabled":  s.cacheOn,
		"cache_ttl_sec":  s.cacheTTL,
		"unified_token":  s.unifiedToken,
		"counts":         s.st.CountSummary(),
		"providers_live": s.reg.Count(),
	}
	if ver, ok := s.st.GetSetting("catalog_version"); ok {
		out["catalog_version"] = ver
	}
	if s.cat != nil {
		out["catalog_public_key"] = s.cat.PublicKeyPEM()
		_, _, out["catalog_published"] = s.cat.Latest()
	}
	if v, ok := s.st.GetSetting("cache_enabled"); ok {
		out["cache_enabled_persisted"] = v == "1"
	}
	writeJSON(w, http.StatusOK, out)
}

// POST /api/settings — update runtime-togglable settings (persisted).
func (s *Server) settingsSet(w http.ResponseWriter, r *http.Request) {
	var in struct {
		CacheEnabled *bool  `json:"cache_enabled"`
		CacheTTLSec  *int64 `json:"cache_ttl_sec"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if in.CacheEnabled != nil {
		s.SetCacheEnabled(*in.CacheEnabled)
	}
	if in.CacheTTLSec != nil && *in.CacheTTLSec > 0 {
		s.SetCacheTTLSec(*in.CacheTTLSec)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// GET /api/settings/api-key — the unified gateway key.
func (s *Server) apiKeyGet(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"apiKey": s.unifiedToken})
}

// POST /api/settings/api-key/regenerate — mint a new gateway key.
func (s *Server) apiKeyRegenerate(w http.ResponseWriter, r *http.Request) {
	tok, err := s.st.RegenerateUnifiedToken()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.unifiedToken = tok
	writeJSON(w, http.StatusOK, map[string]any{"apiKey": tok})
}
