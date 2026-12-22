package store

import (
	"database/sql"
	"strings"
	"time"
)

// --- providers (admin) ---

func (s *Store) ListAllProviders() ([]ProviderRow, error) {
	rows, err := s.DB.Query(`SELECT id,platform,name,base_url,timeout_ms,enabled FROM providers ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ProviderRow{}
	for rows.Next() {
		var p ProviderRow
		if err := rows.Scan(&p.ID, &p.Platform, &p.Name, &p.BaseURL, &p.TimeoutMS, &p.Enabled); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) DeleteProvider(id int64) error {
	_, err := s.DB.Exec(`DELETE FROM providers WHERE id=?`, id)
	return err
}

func (s *Store) SetProviderEnabled(id int64, enabled bool) error {
	_, err := s.DB.Exec(`UPDATE providers SET enabled=? WHERE id=?`, b2i(enabled), id)
	return err
}

// --- api keys (admin) ---

func (s *Store) ListAllKeys() ([]KeyRow, error) {
	rows, err := s.DB.Query(`SELECT id,platform,COALESCE(label,''),COALESCE(base_url,''),status,enabled FROM api_keys ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []KeyRow{}
	for rows.Next() {
		var k KeyRow
		if err := rows.Scan(&k.ID, &k.Platform, &k.Label, &k.BaseURL, &k.Status, &k.Enabled); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

func (s *Store) DeleteKey(id int64) error {
	_, err := s.DB.Exec(`DELETE FROM api_keys WHERE id=?`, id)
	return err
}

func (s *Store) SetKeyEnabled(id int64, enabled bool) error {
	_, err := s.DB.Exec(`UPDATE api_keys SET enabled=? WHERE id=?`, b2i(enabled), id)
	return err
}

// --- models (admin: all rows incl disabled + user-created) ---

type AdminModel struct {
	ID, ContextWindow, Priority, Vision, Tools, RPM int
	Platform, ModelID, DisplayName, Source          string
	Enabled, Retired                                bool
}

func (s *Store) ListAllAdminModels() ([]AdminModel, error) {
	rows, err := s.DB.Query(`SELECT id,platform,model_id,COALESCE(display_name,''),COALESCE(context_window,0),
		COALESCE(rpm_limit,0),priority,supports_vision,supports_tools,enabled,source,
		EXISTS(SELECT 1 FROM catalog_model_tombstones t WHERE t.kind='chat' AND t.platform=models.platform AND t.model_id=models.model_id AND t.source='upstream_eol')
		FROM models ORDER BY source DESC, platform, model_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AdminModel{}
	for rows.Next() {
		var m AdminModel
		var en, src, ret int
		if err := rows.Scan(&m.ID, &m.Platform, &m.ModelID, &m.DisplayName, &m.ContextWindow,
			&m.RPM, &m.Priority, &m.Vision, &m.Tools, &en, &m.Source, &ret); err != nil {
			return nil, err
		}
		m.Enabled = en == 1
		m.Retired = ret == 1
		_ = src
		out = append(out, m)
	}
	return out, rows.Err()
}

// AddUserModel registers an operator-created chat model (source='user' so sync
// never overwrites or prunes it).
func (s *Store) AddUserModel(platform, modelID, displayName string, ctxWindow, priority int) (int64, error) {
	r, err := s.DB.Exec(`INSERT INTO models(platform,model_id,display_name,context_window,priority,supports_tools,source)
		VALUES(?,?,?,?,?,1,'user')`, platform, modelID, displayName, ctxWindow, priority)
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}

func (s *Store) SetModelEnabled(id int64, enabled bool) error {
	_, err := s.DB.Exec(`UPDATE models SET enabled=? WHERE id=?`, b2i(enabled), id)
	return err
}

// DeleteModel removes a row; catalog rows also leave a tombstone so sync does
// not resurrect them.
func (s *Store) DeleteModel(id int64) error {
	var platform, modelID, source string
	err := s.DB.QueryRow(`SELECT platform,model_id,source FROM models WHERE id=?`, id).Scan(&platform, &modelID, &source)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err := s.DB.Exec(`DELETE FROM models WHERE id=?`, id); err != nil {
		return err
	}
	if source == "catalog" {
		return s.AddTombstone("chat", platform, modelID)
	}
	return nil
}

// --- request logging + stats ---

type RequestLog struct {
	Platform, ModelID string
	KeyID             int64
	Status            string
	Input, Output     int
	LatencyMS         int64
	Error             string
}

func (s *Store) LogRequest(r RequestLog) error {
	_, err := s.DB.Exec(`INSERT INTO requests(platform,model_id,key_id,status,input_tokens,output_tokens,latency_ms,error,created_at)
		VALUES(?,?,?,?,?,?,?,?,?)`, r.Platform, r.ModelID, nilIfZero(r.KeyID), r.Status, r.Input, r.Output, r.LatencyMS, nzErr(r.Error), now())
	return err
}

func (s *Store) Stats() (map[string]any, error) {
	out := map[string]any{}
	var total, ok, fail int
	_ = s.DB.QueryRow(`SELECT COUNT(*), COALESCE(SUM(status='ok'),0), COALESCE(SUM(status<>'ok'),0) FROM requests`).Scan(&total, &ok, &fail)
	out["requests_total"] = total
	out["requests_ok"] = ok
	out["requests_fail"] = fail
	var tokIn, tokOut int64
	_ = s.DB.QueryRow(`SELECT COALESCE(SUM(input_tokens),0), COALESCE(SUM(output_tokens),0) FROM requests`).Scan(&tokIn, &tokOut)
	out["tokens_input"] = tokIn
	out["tokens_output"] = tokOut
	rows, err := s.DB.Query(`SELECT platform, COUNT(*), COALESCE(AVG(latency_ms),0) FROM requests GROUP BY platform ORDER BY COUNT(*) DESC`)
	if err == nil {
		var per []map[string]any
		for rows.Next() {
			var p string
			var c int
			var avg float64
			if rows.Scan(&p, &c, &avg) == nil {
				per = append(per, map[string]any{"platform": p, "count": c, "avg_latency_ms": int(avg)})
			}
		}
		rows.Close()
		out["by_platform"] = per
	}
	// recent sample
	recent, _ := s.DB.Query(`SELECT platform,model_id,status,latency_ms,created_at FROM requests ORDER BY id DESC LIMIT 20`)
	if recent != nil {
		var rl []map[string]any
		for recent.Next() {
			var p, m, st, ca string
			var lat int64
			if recent.Scan(&p, &m, &st, &lat, &ca) == nil {
				rl = append(rl, map[string]any{"platform": p, "model": m, "status": st, "latency_ms": lat, "at": ca})
			}
		}
		recent.Close()
		out["recent"] = rl
	}
	return out, nil
}

type RequestRow struct {
	ID, Input, Output, Latency int64
	Platform, ModelID, Status  string
	CreatedAt                  string
	Error                      string
}

// ListRequests returns the most recent request-log rows for the dashboard.
func (s *Store) ListRequests(limit int) ([]RequestRow, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	rows, err := s.DB.Query(`SELECT id,platform,model_id,status,input_tokens,output_tokens,latency_ms,COALESCE(error,''),created_at
		FROM requests ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RequestRow{}
	for rows.Next() {
		var r RequestRow
		if err := rows.Scan(&r.ID, &r.Platform, &r.ModelID, &r.Status, &r.Input, &r.Output, &r.Latency, &r.Error, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Analytics returns a dashboard summary over the last `days` UTC days: a daily
// series (requests/ok/fail/tokens), by-platform and top-model breakdowns.
// AnalyticsRange is the range-aware analytics query (P6 dashboard parity).
// Range: "24h"|"7d"|"30d"|"90d"|"all". "all" has no cutoff (full history).
func (s *Store) AnalyticsRange(rng string) (map[string]any, error) {
	var cutoff string
	switch rng {
	case "", "7d":
		cutoff = cutoffUTC(7)
	case "24h":
		cutoff = cutoffUTC(1)
	case "30d":
		cutoff = cutoffUTC(30)
	case "90d":
		cutoff = cutoffUTC(90)
	case "all":
		cutoff = "" // no WHERE clause; full history
	default:
		cutoff = cutoffUTC(7)
	}

	out := map[string]any{"range": rng, "daily": []any{}, "by_platform": []any{}, "top_models": []any{}, "by_status": []any{}, "by_key": []any{}}
	where := ""
	args := []any{}
	if cutoff != "" {
		where = "WHERE created_at >= ?"
		args = append(args, cutoff)
	}
	// The by-key query JOINs api_keys, which carries its own created_at; qualify
	// the column on `requests` or SQLite reports an ambiguous column name.
	whereR := ""
	argsR := []any{}
	if cutoff != "" {
		whereR = "WHERE r.created_at >= ?"
		argsR = append(argsR, cutoff)
	}

	if rows, err := s.DB.Query("SELECT substr(created_at,1,10) d, COUNT(*), COALESCE(SUM(status='ok'),0), COALESCE(SUM(status<>'ok'),0), COALESCE(SUM(input_tokens+output_tokens),0) FROM requests "+where+" GROUP BY d ORDER BY d", args...); err == nil {
		var daily []any
		for rows.Next() {
			var d string
			var total, ok, fail, tok int64
			if rows.Scan(&d, &total, &ok, &fail, &tok) == nil {
				daily = append(daily, map[string]any{"date": d, "requests": total, "ok": ok, "fail": fail, "tokens": tok})
			}
		}
		rows.Close()
		if daily != nil {
			out["daily"] = daily
		}
	}

	if pr, err := s.DB.Query("SELECT platform, COUNT(*), COALESCE(SUM(input_tokens+output_tokens),0), COALESCE(AVG(latency_ms),0) FROM requests "+where+" AND platform<>'' GROUP BY platform ORDER BY COUNT(*) DESC LIMIT 15", args...); err == nil {
		var per []any
		for pr.Next() {
			var p string
			var c, tok int64
			var avg float64
			if pr.Scan(&p, &c, &tok, &avg) == nil {
				per = append(per, map[string]any{"platform": p, "requests": c, "tokens": tok, "avg_latency_ms": int(avg)})
			}
		}
		pr.Close()
		if per != nil {
			out["by_platform"] = per
		}
	}

	if mr, err := s.DB.Query("SELECT platform, model_id, COUNT(*), COALESCE(SUM(input_tokens+output_tokens),0) FROM requests "+where+" AND model_id<>'' GROUP BY platform, model_id ORDER BY COUNT(*) DESC LIMIT 15", args...); err == nil {
		var top []any
		for mr.Next() {
			var p, m string
			var c, tok int64
			if mr.Scan(&p, &m, &c, &tok) == nil {
				top = append(top, map[string]any{"platform": p, "model": m, "requests": c, "tokens": tok})
			}
		}
		mr.Close()
		if top != nil {
			out["top_models"] = top
		}
	}

	if sr, err := s.DB.Query("SELECT status, COUNT(*), COALESCE(SUM(input_tokens+output_tokens),0) FROM requests "+where+" GROUP BY status ORDER BY COUNT(*) DESC", args...); err == nil {
		var st []any
		for sr.Next() {
			var s2 string
			var c, tok int64
			if sr.Scan(&s2, &c, &tok) == nil {
				st = append(st, map[string]any{"status": s2, "requests": c, "tokens": tok})
			}
		}
		sr.Close()
		if st != nil {
			out["by_status"] = st
		}
	}

	if kr, err := s.DB.Query("SELECT k.platform, COALESCE(k.label,'') label, k.id, COUNT(*) reqs, COALESCE(SUM(r.input_tokens+r.output_tokens),0) tokens FROM requests r LEFT JOIN api_keys k ON r.key_id=k.id "+whereR+" GROUP BY k.id ORDER BY COUNT(*) DESC LIMIT 10", argsR...); err == nil {
		var bk []any
		for kr.Next() {
			var p, label string
			var id int64
			var c, tok int64
			if kr.Scan(&p, &label, &id, &c, &tok) == nil {
				bk = append(bk, map[string]any{"key_id": id, "platform": p, "label": label, "requests": c, "tokens": tok})
			}
		}
		kr.Close()
		if bk != nil {
			out["by_key"] = bk
		}
	}

	var t, ok, fail int64
	var tok int64
	q := "SELECT COUNT(*), COALESCE(SUM(status='ok'),0), COALESCE(SUM(status<>'ok'),0), COALESCE(SUM(input_tokens+output_tokens),0) FROM requests"
	var args2 []any
	if cutoff != "" {
		q += " WHERE created_at >= ?"
		args2 = append(args2, cutoff)
	}
	_ = s.DB.QueryRow(q, args2...).Scan(&t, &ok, &fail, &tok)
	out["total"] = map[string]any{"requests": t, "ok": ok, "fail": fail, "tokens": tok}

	return out, nil
}


func (s *Store) Analytics(days int) (map[string]any, error) {
	if days <= 0 || days > 90 {
		days = 7
	}
	cutoff := cutoffUTC(days)
	out := map[string]any{"days": days, "daily": []map[string]any{}, "by_platform": []map[string]any{}, "top_models": []map[string]any{}}

	rows, err := s.DB.Query(`SELECT substr(created_at,1,10) d, COUNT(*), COALESCE(SUM(status='ok'),0), COALESCE(SUM(status<>'ok'),0),
		COALESCE(SUM(input_tokens+output_tokens),0)
		FROM requests WHERE created_at >= ? GROUP BY d ORDER BY d`, cutoff)
	if err != nil {
		return nil, err
	}
	var daily []map[string]any
	for rows.Next() {
		var d string
		var total, ok, fail int64
		var tok int64
		if rows.Scan(&d, &total, &ok, &fail, &tok) == nil {
			daily = append(daily, map[string]any{"date": d, "requests": total, "ok": ok, "fail": fail, "tokens": tok})
		}
	}
	rows.Close()
	out["daily"] = daily

	if pr, err := s.DB.Query(`SELECT platform, COUNT(*), COALESCE(SUM(input_tokens+output_tokens),0), COALESCE(AVG(latency_ms),0)
		FROM requests WHERE created_at >= ? AND platform<>'' GROUP BY platform ORDER BY COUNT(*) DESC LIMIT 12`, cutoff); err == nil {
		var per []map[string]any
		for pr.Next() {
			var p string
			var c, tok int64
			var avg float64
			if pr.Scan(&p, &c, &tok, &avg) == nil {
				per = append(per, map[string]any{"platform": p, "requests": c, "tokens": tok, "avg_latency_ms": int(avg)})
			}
		}
		pr.Close()
		out["by_platform"] = per
	}
	if mr, err := s.DB.Query(`SELECT platform, model_id, COUNT(*), COALESCE(SUM(input_tokens+output_tokens),0)
		FROM requests WHERE created_at >= ? AND model_id<>'' GROUP BY platform, model_id ORDER BY COUNT(*) DESC LIMIT 10`, cutoff); err == nil {
		var top []map[string]any
		for mr.Next() {
			var p, m string
			var c, tok int64
			if mr.Scan(&p, &m, &c, &tok) == nil {
				top = append(top, map[string]any{"platform": p, "model": m, "requests": c, "tokens": tok})
			}
		}
		mr.Close()
		out["top_models"] = top
	}
	// overall totals in window
	var t, ok, fail int64
	var tok int64
	_ = s.DB.QueryRow(`SELECT COUNT(*), COALESCE(SUM(status='ok'),0), COALESCE(SUM(status<>'ok'),0), COALESCE(SUM(input_tokens+output_tokens),0) FROM requests WHERE created_at >= ?`, cutoff).Scan(&t, &ok, &fail, &tok)
	out["total"] = map[string]any{"requests": t, "ok": ok, "fail": fail, "tokens": tok}
	return out, nil
}

func nilIfZero(v int64) interface{} {
	if v == 0 {
		return nil
	}
	return v
}
func nzErr(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}

// SetKeyStatus records a verification outcome for a key.
func (s *Store) SetKeyStatus(id int64, status string) error {
	_, err := s.DB.Exec(`UPDATE api_keys SET status=?, last_checked_at=? WHERE id=?`, status, now(), id)
	return err
}

// HealthRow is a key with its platform base for probing.
type HealthRow struct {
	ID           int64
	Platform     string
	Label        string
	Status       string
	BaseURL      string
	ProviderBase string
}

func (s *Store) ListKeysForHealth() ([]HealthRow, error) {
	rows, err := s.DB.Query(`SELECT id,platform,COALESCE(label,''),status,COALESCE(base_url,''),
		COALESCE((SELECT base_url FROM providers WHERE platform=api_keys.platform AND enabled=1 ORDER BY id LIMIT 1),'')
		FROM api_keys WHERE enabled=1 ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []HealthRow{}
	for rows.Next() {
		var h HealthRow
		if err := rows.Scan(&h.ID, &h.Platform, &h.Label, &h.Status, &h.BaseURL, &h.ProviderBase); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// --- admin key view (masked + caps + monthly usage), aligned to llmfree Keys page ---

// MonthlyUsage is the current-calendar-month usage for a key.
type MonthlyUsage struct {
	Requests int    `json:"requests"`
	Tokens   int    `json:"tokens"`
	ResetsAt string `json:"resetsAt"`
}

// KeyAdmin is a key as shown on the Keys page (secret is masked).
type KeyAdmin struct {
	ID                int64        `json:"id"`
	Platform          string       `json:"platform"`
	Label             string       `json:"label"`
	MaskedKey         string       `json:"maskedKey"`
	BaseURL           string       `json:"baseUrl"`
	Enabled           int          `json:"enabled"`
	Status            string       `json:"status"`
	LastCheckedAt     string       `json:"lastCheckedAt"`
	MonthlyRequestCap int          `json:"monthlyRequestCap"`
	MonthlyTokenCap   int          `json:"monthlyTokenCap"`
	ProxySet          bool         `json:"proxySet"`
	MonthlyUsage      MonthlyUsage `json:"monthlyUsage"`
}

func monthBounds() (start, next string) {
	y, mo, d := time.Now().UTC().Date()
	_ = d
	start = time.Date(y, mo, 1, 0, 0, 0, 0, time.UTC).Format("2006-01-02 15:04:05")
	nm := mo + 1
	ny := y
	if nm > 12 {
		nm = 1
		ny++
	}
	next = time.Date(ny, time.Month(nm), 1, 0, 0, 0, 0, time.UTC).Format("2006-01-02 15:04:05")
	return
}

func (s *Store) ListKeysAdmin() ([]KeyAdmin, error) {
	rows, err := s.DB.Query(`SELECT id,platform,COALESCE(label,''),COALESCE(base_url,''),status,enabled,
		COALESCE(last_checked_at,''),COALESCE(monthly_request_cap,0),COALESCE(monthly_token_cap,0),
		CASE WHEN proxy_ct IS NOT NULL AND length(proxy_ct)>0 THEN 1 ELSE 0 END
		FROM api_keys ORDER BY platform,id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	start, next := monthBounds()
	out := []KeyAdmin{}
	for rows.Next() {
		var k KeyAdmin
		var proxySet int
		if err := rows.Scan(&k.ID, &k.Platform, &k.Label, &k.BaseURL, &k.Status, &k.Enabled,
			&k.LastCheckedAt, &k.MonthlyRequestCap, &k.MonthlyTokenCap, &proxySet); err != nil {
			return nil, err
		}
		k.ProxySet = proxySet == 1
		if pt, derr := s.DecryptKey(k.ID); derr == nil {
			k.MaskedKey = maskKey(pt)
		}
		var reqs, toks int64
		_ = s.DB.QueryRow(`SELECT COUNT(*),COALESCE(SUM(input_tokens+output_tokens),0) FROM requests
			WHERE key_id=? AND created_at>=? AND created_at<?`, k.ID, start, next).Scan(&reqs, &toks)
		k.MonthlyUsage = MonthlyUsage{Requests: int(reqs), Tokens: int(toks), ResetsAt: next}
		out = append(out, k)
	}
	return out, rows.Err()
}

func maskKey(pt string) string {
	if len(pt) <= 8 {
		return strings.Repeat("•", len(pt))
	}
	return pt[:6] + "…" + pt[len(pt)-4:]
}

// UpdateKey applies a partial edit: label, optional new secret, enabled, caps.
func (s *Store) UpdateKey(id int64, label *string, plaintext *string, enabled *int, reqCap, tokCap *int) error {
	if plaintext != nil && *plaintext != "" {
		if err := s.SetKeySecret(id, *plaintext); err != nil {
			return err
		}
	}
	if label != nil {
		if _, err := s.DB.Exec(`UPDATE api_keys SET label=? WHERE id=?`, *label, id); err != nil {
			return err
		}
	}
	if enabled != nil {
		if _, err := s.DB.Exec(`UPDATE api_keys SET enabled=? WHERE id=?`, *enabled, id); err != nil {
			return err
		}
	}
	if reqCap != nil {
		if _, err := s.DB.Exec(`UPDATE api_keys SET monthly_request_cap=? WHERE id=?`, *reqCap, id); err != nil {
			return err
		}
	}
	if tokCap != nil {
		if _, err := s.DB.Exec(`UPDATE api_keys SET monthly_token_cap=? WHERE id=?`, *tokCap, id); err != nil {
			return err
		}
	}
	return nil
}

// CountModelsForPlatform counts enabled models for a platform (admin notice).
func (s *Store) CountModelsForPlatform(platform string) (int, error) {
	var n int
	err := s.DB.QueryRow(`SELECT COUNT(*) FROM models WHERE platform=? AND enabled=1`, platform).Scan(&n)
	return n, err
}

// OverCap reports whether a key has hit its monthly request or token cap.
func (s *Store) OverCap(keyID int64) bool {
	if keyID <= 0 {
		return false
	}
	var reqCap, tokCap int
	if err := s.DB.QueryRow(`SELECT COALESCE(monthly_request_cap,0),COALESCE(monthly_token_cap,0) FROM api_keys WHERE id=?`, keyID).Scan(&reqCap, &tokCap); err != nil {
		return false
	}
	if reqCap <= 0 && tokCap <= 0 {
		return false
	}
	start, next := monthBounds()
	var reqs, toks int64
	_ = s.DB.QueryRow(`SELECT COUNT(*),COALESCE(SUM(input_tokens+output_tokens),0) FROM requests
		WHERE key_id=? AND created_at>=? AND created_at<?`, keyID, start, next).Scan(&reqs, &toks)
	if reqCap > 0 && reqs >= int64(reqCap) {
		return true
	}
	if tokCap > 0 && toks >= int64(tokCap) {
		return true
	}
	return false
}

// ModelRef identifies an admin model row for discovery/testing.
type ModelRef struct {
	ID       int64
	Platform string
	ModelID  string
}

func (s *Store) GetModelByID(id int64) (*ModelRef, error) {
	var m ModelRef
	err := s.DB.QueryRow(`SELECT id,platform,model_id FROM models WHERE id=?`, id).Scan(&m.ID, &m.Platform, &m.ModelID)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// DiscoveredModel is a model id + kind to register from a live /models probe.
type DiscoveredModel struct {
	Model string `json:"model"`
	Kind  string `json:"kind"`
}

// RegisterDiscovered upserts platform models as source='discovered', enabled.
// Returns how many were newly added vs already present (skipped).
func (s *Store) RegisterDiscovered(platform string, models []DiscoveredModel) (added, skipped int, err error) {
	for _, m := range models {
		if m.Model == "" {
			continue
		}
		var id int64
		q := s.DB.QueryRow(`SELECT id FROM models WHERE platform=? AND model_id=?`, platform, m.Model)
		if q.Scan(&id) == nil {
			// already known -> ensure enabled, mark discovered source
			_, _ = s.DB.Exec(`UPDATE models SET source='discovered', enabled=1 WHERE id=?`, id)
			skipped++
			continue
		}
		_, e := s.DB.Exec(`INSERT INTO models(platform,model_id,display_name,enabled,source) VALUES(?,?,?,1,'discovered')`,
			platform, m.Model, m.Model)
		if e != nil {
			return added, skipped, e
		}
		added++
	}
	return added, skipped, nil
}

// ProbeTarget returns an effective base URL + decrypted credential for a platform,
// preferring a key's own base, else the provider base, else empty (keyless).
func (s *Store) ProbeTarget(platform string) (base, cred string, ok bool) {
	var pbase, providerBase string
	_ = s.DB.QueryRow(`SELECT COALESCE((SELECT base_url FROM providers WHERE platform=? AND enabled=1 ORDER BY id LIMIT 1),'')`, platform).Scan(&providerBase)
	rows, err := s.DB.Query(`SELECT id, COALESCE(base_url,'') FROM api_keys WHERE platform=? AND enabled=1 ORDER BY id`, platform)
	if err != nil {
		return providerBase, "", true // keyless candidate; caller decides
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		var b string
		if rows.Scan(&id, &b) == nil {
			ids = append(ids, id)
			if b != "" && base == "" {
				base = b
			}
		}
	}
	if base == "" {
		base = providerBase
	}
	for _, id := range ids {
		if pt, derr := s.DecryptKey(id); derr == nil {
			return base, pt, true
		}
	}
	_ = pbase
	return base, "", len(ids) == 0 // ok even with no keys if keyless
}

// KeyRoutable reports whether a key is enabled, not known-invalid, and under
// its monthly quota. Router failover uses this so a bad high-ranked provider
// cannot block otherwise healthy models (notably auto/Fusion).
func (s *Store) KeyRoutable(keyID int64) bool {
	if keyID <= 0 {
		return true // keyless endpoint
	}
	var enabled int
	var status string
	if err := s.DB.QueryRow(`SELECT enabled,status FROM api_keys WHERE id=?`, keyID).Scan(&enabled, &status); err != nil {
		return false
	}
	if enabled != 1 || status == "invalid" {
		return false
	}
	return !s.OverCap(keyID)
}

// SetKeyProxy encrypts + stores a per-key egress proxy URL (empty clears).
func (s *Store) SetKeyProxy(id int64, proxyURL string) error {
	if proxyURL == "" {
		_, err := s.DB.Exec(`UPDATE api_keys SET proxy_nonce=NULL, proxy_ct=NULL WHERE id=?`, id)
		return err
	}
	nonce, ct, err := Encrypt(s.encKey, proxyURL)
	if err != nil {
		return err
	}
	_, err = s.DB.Exec(`UPDATE api_keys SET proxy_nonce=?, proxy_ct=? WHERE id=?`, nonce, ct, id)
	return err
}

// GetKeyProxy decrypts a key's egress proxy URL (empty if none).
func (s *Store) GetKeyProxy(id int64) (string, error) {
	var nonce, ct []byte
	err := s.DB.QueryRow(`SELECT proxy_nonce, proxy_ct FROM api_keys WHERE id=?`, id).Scan(&nonce, &ct)
	if err != nil || len(ct) == 0 {
		return "", nil
	}
	pt, derr := Decrypt(s.encKey, nonce, ct)
	if derr != nil {
		return "", derr
	}
	return string(pt), nil
}

// CatalogPlatform is a platform present in the synced catalog with counts.
type CatalogPlatform struct {
	Platform   string `json:"platform"`
	Models     int    `json:"models"`
	HasKey     bool   `json:"hasKey"`
	Configured bool   `json:"configured"`
}

// CatalogPlatforms lists distinct platforms that have enabled models, flagging
// whether each already has a key / provider row. Used by the add-vendor picker.
func (s *Store) CatalogPlatforms() ([]CatalogPlatform, error) {
	rows, err := s.DB.Query(`SELECT platform, COUNT(*) FROM models WHERE enabled=1 GROUP BY platform ORDER BY platform`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	keyPlat := map[string]bool{}
	if kr, err := s.DB.Query(`SELECT DISTINCT platform FROM api_keys`); err == nil {
		for kr.Next() {
			var p string
			kr.Scan(&p)
			keyPlat[p] = true
		}
		kr.Close()
	}
	provPlat := map[string]bool{}
	if pr, err := s.DB.Query(`SELECT DISTINCT platform FROM providers`); err == nil {
		for pr.Next() {
			var p string
			pr.Scan(&p)
			provPlat[p] = true
		}
		pr.Close()
	}
	out := []CatalogPlatform{}
	for rows.Next() {
		var p string
		var n int
		if err := rows.Scan(&p, &n); err != nil {
			return nil, err
		}
		out = append(out, CatalogPlatform{Platform: p, Models: n, HasKey: keyPlat[p], Configured: provPlat[p]})
	}
	return out, rows.Err()
}
