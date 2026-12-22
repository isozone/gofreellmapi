package api

import (
	"encoding/json"
	"fmt"
	"gofreellmapi/internal/auth"
	"gofreellmapi/internal/logx"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"gofreellmapi/internal/provider"
)

// --- stats ---

func (s *Server) analytics(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	rng := q.Get("range")
	if rng == "" {
		// Legacy `days` param: map to the closest range bucket.
		days, _ := strconv.Atoi(q.Get("days"))
		switch {
		case days <= 1:
			rng = "24h"
		case days <= 7:
			rng = "7d"
		case days <= 30:
			rng = "30d"
		default:
			rng = "90d"
		}
	}
	a, err := s.st.AnalyticsRange(rng)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, a)
}

func (s *Server) stats(w http.ResponseWriter, r *http.Request) {
	st, err := s.st.Stats()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	st["providers_live"] = s.reg.Count()
	writeJSON(w, http.StatusOK, st)
}

// --- providers ---

func (s *Server) providersList(w http.ResponseWriter, r *http.Request) {
	ps, err := s.st.ListAllProviders()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"providers": ps})
}

func (s *Server) providerAdd(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Platform  string `json:"platform"`
		Name      string `json:"name"`
		BaseURL   string `json:"base_url"`
		TimeoutMS int    `json:"timeout_ms"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if in.Platform == "" {
		writeErr(w, http.StatusBadRequest, "platform is required")
		return
	}
	name, base := in.Name, in.BaseURL
	if name == "" {
		name = in.Platform
	}
	if in.TimeoutMS <= 0 {
		in.TimeoutMS = 60000
	}
	if err := s.st.AddProvider(in.Platform, name, base, in.TimeoutMS); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.reloadNow()
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true})
}

func idParam(r *http.Request) int64 {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id
}
func bodyEnabled(r *http.Request) (bool, bool) {
	var in struct {
		Enabled *bool `json:"enabled"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&in)
	if in.Enabled == nil {
		return false, false
	}
	return *in.Enabled, true
}

func (s *Server) providerDelete(w http.ResponseWriter, r *http.Request) {
	if err := s.st.DeleteProvider(idParam(r)); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.reloadNow()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) providerToggle(w http.ResponseWriter, r *http.Request) {
	en, ok := bodyEnabled(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "enabled is required")
		return
	}
	if err := s.st.SetProviderEnabled(idParam(r), en); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.reloadNow()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// --- api keys ---

func (s *Server) keysList(w http.ResponseWriter, r *http.Request) {
	ks, err := s.st.ListKeysAdmin()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"keys": ks})
}

func (s *Server) keyPatch(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Label             *string `json:"label"`
		Key               *string `json:"key"`
		Enabled           *int    `json:"enabled"`
		MonthlyRequestCap *int    `json:"monthlyRequestCap"`
		MonthlyTokenCap   *int    `json:"monthlyTokenCap"`
		Proxy             *string `json:"proxy"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if err := s.st.UpdateKey(idParam(r), in.Label, in.Key, in.Enabled, in.MonthlyRequestCap, in.MonthlyTokenCap); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if in.Proxy != nil {
		if err := s.st.SetKeyProxy(idParam(r), *in.Proxy); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	s.reloadNow()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) keyAdd(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Platform          string `json:"platform"`
		Label             string `json:"label"`
		APIKey            string `json:"api_key"`
		Key               string `json:"key"`
		BaseURL           string `json:"base_url"`
		BaseURLCamel      string `json:"baseUrl"`
		MonthlyRequestCap int    `json:"monthlyRequestCap"`
		MonthlyTokenCap   int    `json:"monthlyTokenCap"`
		Proxy             string `json:"proxy"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if in.APIKey == "" {
		in.APIKey = in.Key
	}
	if in.BaseURL == "" {
		in.BaseURL = in.BaseURLCamel
	}
	if in.Platform == "" {
		writeErr(w, http.StatusBadRequest, "platform is required")
		return
	}
	if in.APIKey == "" && !provider.IsKeyless(in.Platform) {
		writeErr(w, http.StatusBadRequest, "api_key is required")
		return
	}
	id, err := s.st.AddKey(in.Platform, in.Label, in.APIKey, in.BaseURL)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if in.MonthlyRequestCap > 0 || in.MonthlyTokenCap > 0 {
		_ = s.st.UpdateKey(id, nil, nil, nil, &in.MonthlyRequestCap, &in.MonthlyTokenCap)
	}
	if in.Proxy != "" {
		_ = s.st.SetKeyProxy(id, in.Proxy)
	}
	s.reloadNow()
	notice := ""
	if n, _ := s.st.CountModelsForPlatform(in.Platform); n == 0 {
		notice = "No models are known for this platform yet. Add a catalog source or discover models."
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "notice": notice})
}

func (s *Server) keyDelete(w http.ResponseWriter, r *http.Request) {
	if err := s.st.DeleteKey(idParam(r)); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.reloadNow()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) keyToggle(w http.ResponseWriter, r *http.Request) {
	en, ok := bodyEnabled(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "enabled is required")
		return
	}
	if err := s.st.SetKeyEnabled(idParam(r), en); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.reloadNow()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// --- models (admin) ---

func (s *Server) adminModelsList(w http.ResponseWriter, r *http.Request) {
	ms, err := s.st.ListAllAdminModels()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": ms})
}

func (s *Server) adminModelAdd(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Platform      string `json:"platform"`
		ModelID       string `json:"model_id"`
		DisplayName   string `json:"display_name"`
		ContextWindow int    `json:"context_window"`
		Priority      int    `json:"priority"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if in.Platform == "" || in.ModelID == "" {
		writeErr(w, http.StatusBadRequest, "platform and model_id are required")
		return
	}
	dn := in.DisplayName
	if dn == "" {
		dn = in.ModelID
	}
	id, err := s.st.AddUserModel(in.Platform, in.ModelID, dn, in.ContextWindow, in.Priority)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.reloadNow()
	writeJSON(w, http.StatusCreated, map[string]any{"id": id})
}

func (s *Server) adminModelToggle(w http.ResponseWriter, r *http.Request) {
	en, ok := bodyEnabled(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "enabled is required")
		return
	}
	if err := s.st.SetModelEnabled(idParam(r), en); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.reloadNow()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) adminModelDelete(w http.ResponseWriter, r *http.Request) {
	if err := s.st.DeleteModel(idParam(r)); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.reloadNow()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// logs serves the two log surfaces the dashboard needs.
//
//   - mode=requests (default, backwards compatible): the per-request audit trail
//     from the requests table, newest first.
//   - mode=server: the live server-log stream (logx ring), polled with a sinceId
//     cursor. This is what Node's /api/logs exposed; the request log moved behind
//     the explicit mode so existing clients keep their shape.
func (s *Server) logs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Get("mode") == "server" {
		s.serverLogs(w, r)
		return
	}
	n, _ := strconv.Atoi(q.Get("limit"))
	rs, err := s.st.ListRequests(n)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"requests": rs})
}

// serverLogs answers the dashboard's polling log viewer.
//
// Contract: the client keeps the nextId it was handed and sends it back as
// sinceId. A caller that is already caught up gets an empty entries list for the
// cost of one comparison, and nextId advances even when every match was
// filtered out so the same tail is never re-scanned.
func (s *Server) serverLogs(w http.ResponseWriter, r *http.Request) {
	if s.logStore == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"entries": []logx.Entry{}, "nextId": 0,
			"counts": map[string]int64{}, "dropped": 0, "available": false,
		})
		return
	}
	q := logx.Query{
		Search:   r.URL.Query().Get("q"),
		Provider: r.URL.Query().Get("provider"),
	}
	q.SinceID, _ = strconv.ParseInt(r.URL.Query().Get("sinceId"), 10, 64)
	q.Limit, _ = strconv.Atoi(r.URL.Query().Get("limit"))
	if raw := r.URL.Query().Get("levels"); raw != "" {
		for _, part := range strings.Split(raw, ",") {
			if p := strings.TrimSpace(part); p != "" {
				q.Levels = append(q.Levels, p)
			}
		}
	}
	entries, nextID := s.logStore.Query(q)
	writeJSON(w, http.StatusOK, map[string]any{
		"entries":   entries,
		"nextId":    nextID,
		"counts":    s.logStore.Counts(),
		"dropped":   s.logStore.Dropped(),
		"available": true,
	})
}

// clearServerLogs empties the live ring (the durable warn/error rows stay).
func (s *Server) clearServerLogs(w http.ResponseWriter, _ *http.Request) {
	if s.logStore != nil {
		s.logStore.Clear()
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) reloadProviders(w http.ResponseWriter, r *http.Request) {
	if s.reload == nil {
		writeErr(w, http.StatusNotImplemented, "reload unavailable")
		return
	}
	if err := s.reload(); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "providers": s.reg.Count()})
}

// --- static SPA ---

func (s *Server) serveStatic(w http.ResponseWriter, r *http.Request) {
	// Single-binary release: serve the embedded dashboard (rooted at "dist").
	if s.staticDir == "" && s.embedded != nil {
		s.serveEmbedded(w, r)
		return
	}
	upath := filepath.Clean(r.URL.Path)
	if upath == "/" || upath == "." {
		upath = "/index.html"
	}
	full := filepath.Join(s.staticDir, upath)
	// Guard against path traversal outside the static root.
	if !filepath.IsAbs(full) || (len(full) > len(s.staticDir) && full[:len(s.staticDir)] != filepath.Clean(s.staticDir)) {
		http.NotFound(w, r)
		return
	}
	// SPA: any path that isn't a real file on disk falls back to index.html
	// (client-side routes may contain dots, e.g. /models/chat/agnes-3.0-flash).
	if info, err := os.Stat(full); err != nil || info.IsDir() {
		http.ServeFile(w, r, filepath.Join(s.staticDir, "index.html"))
		return
	}
	http.ServeFile(w, r, full)
}

// GET /api/keys/{id}/reveal -> plaintext secret (session-authed; for the admin
// "copy key" action). Audited implicitly via the session guard.
func (s *Server) keyReveal(w http.ResponseWriter, r *http.Request) {
	pt, err := s.st.DecryptKey(idParam(r))
	if err != nil {
		writeErr(w, http.StatusNotFound, "key not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"key": pt})
}

// --- keys export / import (aligned to llmfree: password reauth + formats) ---

type exportedKey struct {
	Platform string `json:"platform"`
	Label    string `json:"label"`
	Key      string `json:"key"`
}

var nonAlnum = regexp.MustCompile(`[^A-Za-z0-9]+`)

func csvEsc(v string) string {
	if strings.ContainsAny(v, ",\"\n") {
		return `"` + strings.ReplaceAll(v, `"`, `""`) + `"`
	}
	return v
}

// GET /api/keys/export?format=json|env|csv&healthy=1  (x-reauth-password header)
func (s *Server) keysExport(w http.ResponseWriter, r *http.Request) {
	_, hash, ok := s.st.GetUserByID(currentUserID(r))
	if !ok {
		writeErr(w, http.StatusUnauthorized, "invalid or expired session")
		return
	}
	pw := r.Header.Get("x-reauth-password")
	if pw == "" {
		writeErr(w, http.StatusUnauthorized, "需要重新输入密码以导出密钥")
		return
	}
	if !auth.VerifyPassword(hash, pw) {
		writeErr(w, http.StatusForbidden, "密码不正确")
		return
	}
	format := r.URL.Query().Get("format")
	if format != "env" && format != "csv" {
		format = "json"
	}
	healthyOnly := r.URL.Query().Get("healthy") == "1" || r.URL.Query().Get("healthy") == "true"
	rows, err := s.st.ListKeysAdmin()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	var out []exportedKey
	for _, k := range rows {
		if healthyOnly && k.Status != "healthy" {
			continue
		}
		if plain, derr := s.st.DecryptKey(k.ID); derr == nil {
			out = append(out, exportedKey{k.Platform, k.Label, plain})
		}
	}
	switch format {
	case "env":
		var b strings.Builder
		b.WriteString("# GOFREELLMAPI keys export\n")
		for i, k := range out {
			name := strings.ToUpper(nonAlnum.ReplaceAllString(k.Platform, "_"))
			b.WriteString(fmt.Sprintf("GOFREE_%s_%d=%s # %s\n", name, i+1, k.Key, k.Label))
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="keys.env"`)
		_, _ = w.Write([]byte(b.String()))
	case "csv":
		var b strings.Builder
		b.WriteString("platform,label,key\n")
		for _, k := range out {
			b.WriteString(fmt.Sprintf("%s,%s,%s\n", csvEsc(k.Platform), csvEsc(k.Label), csvEsc(k.Key)))
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="keys.csv"`)
		_, _ = w.Write([]byte(b.String()))
	default:
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", `attachment; filename="keys.json"`)
		_ = json.NewEncoder(w).Encode(map[string]any{"exported_at": time.Now().UTC().Format("2006-01-02 15:04:05"), "count": len(out), "keys": out})
	}
}

// POST /api/keys/import {keys:[{platform,key,label}]}
func (s *Server) keysImport(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Keys []struct {
			Platform string `json:"platform"`
			Key      string `json:"key"`
			Label    string `json:"label"`
		} `json:"keys"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if len(in.Keys) > 5000 {
		writeErr(w, http.StatusBadRequest, "too many keys")
		return
	}
	imported, skipped := 0, 0
	var errs []string
	for i, k := range in.Keys {
		if strings.TrimSpace(k.Platform) == "" || strings.TrimSpace(k.Key) == "" {
			skipped++
			errs = append(errs, fmt.Sprintf("row %d: platform/key 缺失", i+1))
			continue
		}
		if _, err := s.st.AddKey(k.Platform, k.Label, k.Key, ""); err != nil {
			skipped++
			errs = append(errs, fmt.Sprintf("row %d: %v", i+1, err))
			continue
		}
		imported++
	}
	s.reloadNow()
	writeJSON(w, http.StatusOK, map[string]any{"imported": imported, "skipped": skipped, "errors": errs})
}

// serveEmbedded serves the go:embed dashboard (fs rooted at "dist") with SPA fallback.
func (s *Server) serveEmbedded(w http.ResponseWriter, r *http.Request) {
	upath := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if upath == "" {
		upath = "index.html"
	}
	data, err := fs.ReadFile(s.embedded, "dist/"+upath)
	if err != nil {
		// SPA: unknown route -> index.html (client-side routes may contain dots).
		data, err = fs.ReadFile(s.embedded, "dist/index.html")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(data)
		return
	}
	if ct := mime.TypeByExtension(path.Ext(upath)); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	_, _ = w.Write(data)
}

// GET /api/platforms — catalog platforms for the add-vendor picker, each with a
// display name, model count, existing key/provider flags, and a signup URL.
func (s *Server) platformsList(w http.ResponseWriter, r *http.Request) {
	cps, err := s.st.CatalogPlatforms()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	names := map[string]string{}
	if provs, _ := s.st.ListAllProviders(); provs != nil {
		for _, p := range provs {
			if p.Name != "" {
				names[p.Platform] = p.Name
			}
		}
	}
	type out struct {
		Platform   string `json:"platform"`
		Name       string `json:"name"`
		Models     int    `json:"models"`
		HasKey     bool   `json:"hasKey"`
		Configured bool   `json:"configured"`
		SignupURL  string `json:"signupUrl"`
	}
	list := make([]out, 0, len(cps))
	for _, c := range cps {
		name := names[c.Platform]
		if name == "" {
			name = c.Platform
		}
		signup := provider.SignupURL(c.Platform)
		if signup == "" {
			signup = provider.Homepage(c.Platform) // best-effort official site for registration
		}
		list = append(list, out{c.Platform, name, c.Models, c.HasKey, c.Configured, signup})
	}
	writeJSON(w, http.StatusOK, map[string]any{"platforms": list})
}
