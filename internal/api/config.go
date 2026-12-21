package api

import (
	"encoding/json"
	"net/http"
	"time"

	"gofreellmapi/internal/auth"
)

// Declarative config: apply a manifest idempotently (seed admin/providers/keys/
// models/catalog sources). Mirrors llmfree's declarative-config surface in spirit.
type manifest struct {
	Admin          *adminSpec   `json:"admin"`
	Providers      []provSpec   `json:"providers"`
	Keys           []keySpec    `json:"keys"`
	Models         []modelSpec  `json:"models"`
	CatalogSources []sourceSpec `json:"catalog_sources"`
}
type adminSpec struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}
type provSpec struct {
	Platform  string `json:"platform"`
	Name      string `json:"name"`
	BaseURL   string `json:"base_url"`
	TimeoutMS int    `json:"timeout_ms"`
}
type keySpec struct {
	Platform string `json:"platform"`
	Label    string `json:"label"`
	APIKey   string `json:"api_key"`
	BaseURL  string `json:"base_url"`
}
type modelSpec struct {
	Platform      string `json:"platform"`
	ModelID       string `json:"model_id"`
	DisplayName   string `json:"display_name"`
	ContextWindow int    `json:"context_window"`
}
type sourceSpec struct {
	Name      string `json:"name"`
	BaseURL   string `json:"base_url"`
	PublicKey string `json:"public_key"`
	Priority  int    `json:"priority"`
}

// POST /api/config — apply a declarative manifest.
func (s *Server) configApply(w http.ResponseWriter, r *http.Request) {
	var m manifest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&m); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	res := map[string]int{"admin": 0, "providers": 0, "keys": 0, "models": 0, "sources": 0}
	if m.Admin != nil && m.Admin.Email != "" && m.Admin.Password != "" {
		if _, _, ok, _ := s.st.GetUserByEmail(m.Admin.Email); !ok {
			if hash, err := auth.HashPassword(m.Admin.Password); err == nil {
				if _, err := s.st.AddUser(m.Admin.Email, hash); err == nil {
					res["admin"] = 1
				}
			}
		}
	}
	for _, p := range m.Providers {
		if p.Platform == "" {
			continue
		}
		tm := p.TimeoutMS
		if tm <= 0 {
			tm = 60000
		}
		name := p.Name
		if name == "" {
			name = p.Platform
		}
		if s.st.AddProvider(p.Platform, name, p.BaseURL, tm) == nil {
			res["providers"]++
		}
	}
	for _, k := range m.Keys {
		if k.Platform == "" || k.APIKey == "" {
			continue
		}
		if _, err := s.st.AddKey(k.Platform, k.Label, k.APIKey, k.BaseURL); err == nil {
			res["keys"]++
		}
	}
	for _, mo := range m.Models {
		if mo.Platform == "" || mo.ModelID == "" {
			continue
		}
		dn := mo.DisplayName
		if dn == "" {
			dn = mo.ModelID
		}
		if _, err := s.st.AddUserModel(mo.Platform, mo.ModelID, dn, mo.ContextWindow, 0); err == nil {
			res["models"]++
		}
	}
	for _, cs := range m.CatalogSources {
		if cs.BaseURL == "" {
			continue
		}
		if _, err := s.st.AddCatalogSource(cs.Name, cs.BaseURL, cs.PublicKey, cs.Priority); err == nil {
			res["sources"]++
		}
	}
	s.reloadNow()
	if res["sources"] > 0 {
		go func() {
			time.Sleep(200 * time.Millisecond)
			if s.cat != nil {
				_, _ = s.cat.SyncAll()
			}
		}()
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "applied": res})
}
