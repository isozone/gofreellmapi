package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"
)

// GET /v1/latest — serve the locally re-signed merged catalog document.
func (s *Server) catalogLatest(w http.ResponseWriter, r *http.Request) {
	raw, sig, ok := s.cat.Latest()
	if !ok {
		writeErr(w, http.StatusNotFound, "no catalog collected yet — POST /api/catalog/sync first")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("x-catalog-signature", sig)
	w.Header().Set("x-catalog-public-key", s.cat.PublicKeyPEM())
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

// GET /api/catalog — state summary for the dashboard.
func (s *Server) catalogState(w http.ResponseWriter, r *http.Request) {
	srcs, err := s.st.ListCatalogSources()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	ver, _ := s.st.GetSetting("catalog_version")
	applied, _ := s.st.GetSetting("catalog_applied_at")
	_, _, published := s.cat.Latest()
	writeJSON(w, http.StatusOK, map[string]any{
		"sources": srcs, "local_version": ver, "applied_at": applied,
		"published": published, "public_key": s.cat.PublicKeyPEM(),
	})
}

func (s *Server) catalogSourcesList(w http.ResponseWriter, r *http.Request) {
	srcs, err := s.st.ListCatalogSources()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sources": srcs})
}

type sourceReq struct {
	Name      string `json:"name"`
	BaseURL   string `json:"base_url"`
	PublicKey string `json:"public_key"`
	Priority  int    `json:"priority"`
	Enabled   *int   `json:"enabled"`
}

func (s *Server) catalogSourceAdd(w http.ResponseWriter, r *http.Request) {
	var in sourceReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if in.BaseURL == "" {
		writeErr(w, http.StatusBadRequest, "base_url is required")
		return
	}
	id, err := s.st.AddCatalogSource(in.Name, in.BaseURL, in.PublicKey, in.Priority)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id})
}

func (s *Server) catalogSourceUpdate(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var in sourceReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	en := 1
	if in.Enabled != nil {
		en = *in.Enabled
	}
	if err := s.st.UpdateCatalogSource(id, in.Name, in.BaseURL, in.PublicKey, in.Priority, en); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) catalogSourceDelete(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err := s.st.DeleteCatalogSource(id); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// GET /api/catalog/overview — sources, per-source merged inventory, and tombstones.
func (s *Server) catalogOverview(w http.ResponseWriter, r *http.Request) {
	srcs, _ := s.st.ListCatalogSources()
	inv, _ := s.st.InventoryBySource()
	tombs, _ := s.st.ListTombstonesAll()
	ver, _ := s.st.GetSetting("catalog_version")
	_, _, published := s.cat.Latest()
	writeJSON(w, http.StatusOK, map[string]any{
		"sources": srcs, "inventory": inv, "tombstones": tombs,
		"local_version": ver, "published": published,
	})
}

// POST /api/catalog/tombstones/clear — remove a tombstone so a model may return
// on the next sync.
func (s *Server) catalogTombstoneClear(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Kind     string `json:"kind"`
		Platform string `json:"platform"`
		ModelID  string `json:"model_id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil || in.Kind == "" || in.Platform == "" || in.ModelID == "" {
		writeErr(w, http.StatusBadRequest, "kind, platform and model_id are required")
		return
	}
	if err := s.st.ClearTombstone(in.Kind, in.Platform, in.ModelID); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// POST /api/catalog/sync — fetch + verify + union-merge all enabled sources.
func (s *Server) catalogSync(w http.ResponseWriter, r *http.Request) {
	c, err := s.cat.SyncAll()
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{
			"ok": false, "error": err.Error(), "catalog": s.catalogSummary(),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "counts": c, "catalog": s.catalogSummary(),
	})
}

func (s *Server) catalogSummary() map[string]any {
	srcs, _ := s.st.ListCatalogSources()
	ver, _ := s.st.GetSetting("catalog_version")
	now := time.Now().UTC().Format("2006-01-02 15:04:05")
	return map[string]any{"sources": srcs, "local_version": ver, "at": now}
}
