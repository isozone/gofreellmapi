package api

import (
	"net/http"
	"time"

	"gofreellmapi/internal/provider"
	"gofreellmapi/internal/store"
)

// GET /api/health — key statuses for the Keys page.
func (s *Server) healthKeys(w http.ResponseWriter, r *http.Request) {
	rows, err := s.st.ListKeysForHealth()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for _, h := range rows {
		out = append(out, map[string]any{"id": h.ID, "platform": h.Platform, "label": h.Label, "status": h.Status})
	}
	writeJSON(w, http.StatusOK, map[string]any{"keys": out})
}

// POST /api/health/check-all — probe each enabled key against its /models endpoint.
func (s *Server) healthCheckAll(w http.ResponseWriter, r *http.Request) {
	rows, err := s.st.ListKeysForHealth()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	client := &http.Client{Timeout: 20 * time.Second}
	res := map[string]int{"healthy": 0, "invalid": 0, "error": 0}
	for _, h := range rows {
		key, derr := s.st.DecryptKey(h.ID)
		if derr != nil {
			res["error"]++
			continue
		}
		base, cred := provider.ResolveEndpoint(h.Platform, h.ProviderBase, h.BaseURL, key)
		if base == "" {
			_ = s.st.SetKeyStatus(h.ID, "no_endpoint")
			res["error"]++
			continue
		}
		status := s.probeModels(client, base, cred)
		_ = s.st.SetKeyStatus(h.ID, status)
		res[status]++
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "result": res, "checked": len(rows)})
}

// probeModels returns healthy|invalid|error by GET {base}/models.
func (s *Server) probeModels(client *http.Client, base, cred string) string {
	req, err := http.NewRequest(http.MethodGet, base+"/models", nil)
	if err != nil {
		return "error"
	}
	if cred != "" {
		req.Header.Set("Authorization", "Bearer "+cred)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "error"
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return "healthy"
	case resp.StatusCode == 401 || resp.StatusCode == 403:
		return "invalid"
	case resp.StatusCode >= 500:
		return "error"
	default:
		return "healthy" // 4xx like 429/404 still proves the key authenticated
	}
}

// POST /api/keys/{id}/checkin — clear the platform's cooldown + re-probe health.
func (s *Server) keyCheckin(w http.ResponseWriter, r *http.Request) {
	rows, _ := s.st.ListKeysForHealth()
	var target *store.HealthRow
	for i := range rows {
		if rows[i].ID == idParam(r) {
			target = &rows[i]
			break
		}
	}
	if target == nil {
		writeErr(w, http.StatusNotFound, "key not found")
		return
	}
	s.rt.Unbench(target.Platform) // clear cooldown so it can serve again immediately
	key, derr := s.st.DecryptKey(target.ID)
	if derr != nil {
		writeErr(w, http.StatusInternalServerError, derr.Error())
		return
	}
	base, cred := provider.ResolveEndpoint(target.Platform, target.ProviderBase, target.BaseURL, key)
	status := "no_endpoint"
	if base != "" {
		status = s.probeModels(&http.Client{Timeout: 20 * time.Second}, base, cred)
	}
	_ = s.st.SetKeyStatus(target.ID, status)
	s.reloadNow()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "status": status, "cooldownCleared": true})
}

// GET /api/quota-signals — per-platform health / cap / cooldown rollup.
func (s *Server) quotaSignals(w http.ResponseWriter, r *http.Request) {
	rows, err := s.st.ListKeysAdmin()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	type sig struct {
		Platform     string  `json:"platform"`
		Keys         int     `json:"keys"`
		Healthy      int     `json:"healthy"`
		Invalid      int     `json:"invalid"`
		Unknown      int     `json:"unknown"`
		OverCap      int     `json:"overCap"`
		Benched      bool    `json:"benched"`
		CooldownSecs float64 `json:"cooldownSeconds"`
		// P3: live per-key rate stats (summed across keys on this platform).
		RateStats []store.KeyRateStats `json:"rateStats,omitempty"`
	}
	by := map[string]*sig{}
	order := []string{}
	for _, k := range rows {
		sg, ok := by[k.Platform]
		if !ok {
			sg = &sig{Platform: k.Platform}
			by[k.Platform] = sg
			order = append(order, k.Platform)
		}
		sg.Keys++
		switch k.Status {
		case "healthy":
			sg.Healthy++
		case "invalid":
			sg.Invalid++
		default:
			sg.Unknown++
		}
		if k.ID > 0 && s.st.OverCap(k.ID) {
			sg.OverCap++
		}
	}
	for _, p := range order {
		if d := s.rt.CooldownRemaining(p); d > 0 {
			by[p].Benched = true
			by[p].CooldownSecs = d.Seconds()
		}
		// P3: attach live per-key rate stats for keys on this platform.
		if s.rateTracker != nil {
			for _, k := range rows {
				if k.Platform != p || k.ID <= 0 {
					continue
				}
 				st := s.rateTracker.Stats(k.ID)
				if st.RPM > 0 || st.RPD > 0 || st.TPM > 0 || st.TPD > 0 {
					by[p].RateStats = append(by[p].RateStats, st)
				}
			}
		}
	}
	out := make([]sig, 0, len(order))
	for _, p := range order {
		out = append(out, *by[p])
	}
	writeJSON(w, http.StatusOK, map[string]any{"signals": out})
}
