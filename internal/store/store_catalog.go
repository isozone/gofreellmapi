package store

import "database/sql"

// --- catalog sources ---

type CatalogSource struct {
	ID         int64
	Name       string
	BaseURL    string
	PublicKey  string
	Priority   int
	Enabled    int
	LastSyncAt string
	LastVer    string
	LastError  string
}

func (s *Store) AddCatalogSource(name, baseURL, publicKey string, priority int) (int64, error) {
	r, err := s.DB.Exec(`INSERT INTO catalog_sources(name,base_url,public_key,priority) VALUES(?,?,?,?)
		ON CONFLICT(base_url) DO UPDATE SET name=excluded.name, public_key=excluded.public_key, priority=excluded.priority`,
		name, baseURL, publicKey, priority)
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}

func (s *Store) UpdateCatalogSource(id int64, name, baseURL, publicKey string, priority, enabled int) error {
	_, err := s.DB.Exec(`UPDATE catalog_sources SET name=?, base_url=?, public_key=?, priority=?, enabled=? WHERE id=?`,
		name, baseURL, publicKey, priority, enabled, id)
	return err
}

func (s *Store) DeleteCatalogSource(id int64) error {
	_, err := s.DB.Exec(`DELETE FROM catalog_sources WHERE id=?`, id)
	return err
}

func (s *Store) ListCatalogSources() ([]CatalogSource, error) {
	rows, err := s.DB.Query(`SELECT id,name,base_url,COALESCE(public_key,''),priority,enabled,
		COALESCE(last_sync_at,''),COALESCE(last_version,''),COALESCE(last_error,'')
		FROM catalog_sources ORDER BY priority,id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CatalogSource{}
	for rows.Next() {
		var c CatalogSource
		if err := rows.Scan(&c.ID, &c.Name, &c.BaseURL, &c.PublicKey, &c.Priority, &c.Enabled,
			&c.LastSyncAt, &c.LastVer, &c.LastError); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) SetCatalogSourceResult(id int64, version, syncAt, lastErr string) error {
	if lastErr == "" {
		_, err := s.DB.Exec(`UPDATE catalog_sources SET last_version=?, last_sync_at=?, last_error=NULL WHERE id=?`, version, syncAt, id)
		return err
	}
	_, err := s.DB.Exec(`UPDATE catalog_sources SET last_sync_at=?, last_error=? WHERE id=?`, syncAt, lastErr, id)
	return err
}

// --- tombstones (models the operator deleted; sync must not resurrect them) ---

func (s *Store) IsTombstoned(kind, platform, modelID string) bool {
	var n int
	_ = s.DB.QueryRow(`SELECT 1 FROM catalog_model_tombstones WHERE kind=? AND platform=? AND model_id=?`, kind, platform, modelID).Scan(&n)
	return n == 1
}

// TombstoneSet snapshots every tombstone as a "kind:platform:model" set. Call
// this BEFORE opening a write transaction so the merge can consult it without
// needing a second connection (SetMaxOpenConns(1) would otherwise deadlock).
// TombstoneSet returns only USER (operator-delete) tombstones, which suppress
// resurrection. Upstream-EOL retirement tombstones must NOT block re-listing.
func (s *Store) TombstoneSet() (map[string]bool, error) {
	rows, err := s.DB.Query(`SELECT kind,platform,model_id FROM catalog_model_tombstones WHERE COALESCE(source,'user')='user'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var kind, p, m string
		if err := rows.Scan(&kind, &p, &m); err != nil {
			return nil, err
		}
		out[kind+":"+p+":"+m] = true
	}
	return out, rows.Err()
}

func (s *Store) AddTombstone(kind, platform, modelID string) error {
	_, err := s.DB.Exec(`INSERT INTO catalog_model_tombstones(kind,platform,model_id,created_at) VALUES(?,?,?,?)
		ON CONFLICT(kind,platform,model_id) DO NOTHING`, kind, platform, modelID, now())
	return err
}

func (s *Store) ClearTombstone(kind, platform, modelID string) error {
	_, err := s.DB.Exec(`DELETE FROM catalog_model_tombstones WHERE kind=? AND platform=? AND model_id=?`, kind, platform, modelID)
	return err
}

func (s *Store) ListTombstones(kind string) ([][2]string, error) {
	rows, err := s.DB.Query(`SELECT platform,model_id FROM catalog_model_tombstones WHERE kind=? ORDER BY platform,model_id`, kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out [][2]string
	for rows.Next() {
		var p, m string
		if err := rows.Scan(&p, &m); err != nil {
			return nil, err
		}
		out = append(out, [2]string{p, m})
	}
	return out, rows.Err()
}

// --- upserts used by the merge (source-tagged, user rows untouched) ---

type ChatModel struct {
	Platform, ModelID, DisplayName    string
	IntelligenceRank, SpeedRank       int
	SizeLabel, MonthlyTokenBudget     string
	ContextWindow, RPM, RPD, TPM, TPD *int
	SupportsVision, SupportsTools     *bool
	Enabled                           bool
	CatalogSourceID                   int64
}

// UpsertChatModel applies a catalog chat row. It never overwrites a row the
// operator created (source='user'); returns inserted/updated for counting.
func (s *Store) UpsertChatModel(tx *sql.Tx, m ChatModel) (status string, err error) {
	var id int64
	var source string
	err = tx.QueryRow(`SELECT id, source FROM models WHERE platform=? AND model_id=?`, m.Platform, m.ModelID).Scan(&id, &source)
	if err == sql.ErrNoRows {
		_, err = tx.Exec(`INSERT INTO models(platform,model_id,display_name,intelligence_rank,speed_rank,size_label,
			rpm_limit,rpd_limit,tpm_limit,tpd_limit,monthly_token_budget,context_window,
			supports_vision,supports_tools,enabled,source,catalog_source_id)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,'catalog',?)`,
			m.Platform, m.ModelID, m.DisplayName, m.IntelligenceRank, m.SpeedRank, m.SizeLabel,
			pi(m.RPM), pi(m.RPD), pi(m.TPM), pi(m.TPD), m.MonthlyTokenBudget, pi(m.ContextWindow),
			pbi(m.SupportsVision), pbi(m.SupportsTools), b2i(m.Enabled), m.CatalogSourceID)
		return "inserted", err
	}
	if err != nil {
		return "", err
	}
	if source == "user" {
		return "skipped_user", nil
	}
	_, err = tx.Exec(`UPDATE models SET display_name=?, intelligence_rank=?, speed_rank=?, size_label=?,
		rpm_limit=?, rpd_limit=?, tpm_limit=?, tpd_limit=?, monthly_token_budget=?, context_window=?,
		supports_vision=?, supports_tools=?, enabled=?, source='catalog', catalog_source_id=? WHERE id=?`,
		m.DisplayName, m.IntelligenceRank, m.SpeedRank, m.SizeLabel,
		pi(m.RPM), pi(m.RPD), pi(m.TPM), pi(m.TPD), m.MonthlyTokenBudget, pi(m.ContextWindow),
		pbi(m.SupportsVision), pbi(m.SupportsTools), b2i(m.Enabled), m.CatalogSourceID, id)
	return "updated", err
}

type MediaRow struct {
	Platform, ModelID, DisplayName string
	Modality                       string
	Priority                       int
	Enabled                        bool
	QuotaLabel                     string
	MetaJSON                       string // empty => NULL
	CatalogSourceID                int64
}

func (s *Store) UpsertMedia(tx *sql.Tx, m MediaRow) (status string, err error) {
	var id int64
	var source string
	err = tx.QueryRow(`SELECT id, source FROM media_models WHERE platform=? AND model_id=? AND modality=?`, m.Platform, m.ModelID, m.Modality).Scan(&id, &source)
	if err == sql.ErrNoRows {
		_, err = tx.Exec(`INSERT INTO media_models(platform,model_id,display_name,modality,priority,enabled,quota_label,meta_json,source,catalog_source_id)
			VALUES(?,?,?,?,?,?,?,?, 'catalog', ?)`,
			m.Platform, m.ModelID, m.DisplayName, m.Modality, m.Priority, b2i(m.Enabled), m.QuotaLabel, nz(m.MetaJSON), m.CatalogSourceID)
		return "inserted", err
	}
	if err != nil {
		return "", err
	}
	if source == "user" {
		return "skipped_user", nil
	}
	_, err = tx.Exec(`UPDATE media_models SET display_name=?, priority=?, enabled=?, quota_label=?, meta_json=?, source='catalog', catalog_source_id=? WHERE id=?`,
		m.DisplayName, m.Priority, b2i(m.Enabled), m.QuotaLabel, nz(m.MetaJSON), m.CatalogSourceID, id)
	return "updated", err
}

type EmbeddingRow struct {
	Family, Platform, ModelID, DisplayName string
	Dimensions                             int
	MaxInputTokens                         *int
	Priority                               int
	Enabled                                bool
	QuotaLabel                             string
	RPM, RPD, TPM, TPD                     *int
	CatalogSourceID                        int64
}

func (s *Store) UpsertEmbedding(tx *sql.Tx, m EmbeddingRow) (status string, err error) {
	var id int64
	var source string
	err = tx.QueryRow(`SELECT id, source FROM embedding_models WHERE platform=? AND model_id=?`, m.Platform, m.ModelID).Scan(&id, &source)
	if err == sql.ErrNoRows {
		_, err = tx.Exec(`INSERT INTO embedding_models(family,platform,model_id,display_name,dimensions,max_input_tokens,
			priority,enabled,quota_label,rpm_limit,rpd_limit,tpm_limit,tpd_limit,source,catalog_source_id)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?, 'catalog', ?)`,
			m.Family, m.Platform, m.ModelID, m.DisplayName, m.Dimensions, pi(m.MaxInputTokens),
			m.Priority, b2i(m.Enabled), m.QuotaLabel, pi(m.RPM), pi(m.RPD), pi(m.TPM), pi(m.TPD), m.CatalogSourceID)
		return "inserted", err
	}
	if err != nil {
		return "", err
	}
	if source == "user" {
		return "skipped_user", nil
	}
	_, err = tx.Exec(`UPDATE embedding_models SET family=?, display_name=?, dimensions=?, max_input_tokens=?,
		priority=?, enabled=?, quota_label=?, rpm_limit=?, rpd_limit=?, tpm_limit=?, tpd_limit=?, source='catalog', catalog_source_id=? WHERE id=?`,
		m.Family, m.DisplayName, m.Dimensions, pi(m.MaxInputTokens), m.Priority, b2i(m.Enabled), m.QuotaLabel,
		pi(m.RPM), pi(m.RPD), pi(m.TPM), pi(m.TPD), m.CatalogSourceID, id)
	return "updated", err
}

// UpsertQuirk resets and rewrites a quirk's targets (catalog-owned rows).
func (s *Store) UpsertQuirk(tx *sql.Tx, slug, title, body, severity string, targets [][2]*string) (int64, error) {
	nowMs := timeNowMs()
	var id int64
	err := tx.QueryRow(`SELECT id FROM quirks WHERE slug=?`, slug).Scan(&id)
	if err == sql.ErrNoRows {
		r, err := tx.Exec(`INSERT INTO quirks(slug,title,body,severity,created_at_ms,updated_at_ms) VALUES(?,?,?,?,?,?)`,
			slug, title, body, severity, nowMs, nowMs)
		if err != nil {
			return 0, err
		}
		id64, _ := r.LastInsertId()
		id = id64
	} else if err != nil {
		return 0, err
	} else {
		if _, err := tx.Exec(`UPDATE quirks SET title=?, body=?, severity=?, updated_at_ms=? WHERE id=?`, title, body, severity, nowMs, id); err != nil {
			return 0, err
		}
		if _, err := tx.Exec(`DELETE FROM quirk_targets WHERE quirk_id=?`, id); err != nil {
			return 0, err
		}
	}
	for _, t := range targets {
		if _, err := tx.Exec(`INSERT INTO quirk_targets(quirk_id,platform,model_glob) VALUES(?,?,?)`, id, ps(t[0]), ps(t[1])); err != nil {
			return 0, err
		}
	}
	return id, nil
}

// Prune removes catalog-owned rows absent from the current union (set of keys).
func (s *Store) PruneChat(tx *sql.Tx, keep map[string]bool) (int, error) {
	return s.prune(tx, "models", "platform || ':' || model_id", keep)
}
func (s *Store) PruneMedia(tx *sql.Tx, keep map[string]bool) (int, error) {
	return s.prune(tx, "media_models", "platform || ':' || model_id || ':' || modality", keep)
}
func (s *Store) PruneEmbedding(tx *sql.Tx, keep map[string]bool) (int, error) {
	return s.prune(tx, "embedding_models", "platform || ':' || model_id", keep)
}

func (s *Store) prune(tx *sql.Tx, table, keyExpr string, keep map[string]bool) (int, error) {
	rows, err := tx.Query(`SELECT id, ` + keyExpr + ` FROM ` + table + ` WHERE source='catalog'`)
	if err != nil {
		return 0, err
	}
	var del []int64
	for rows.Next() {
		var id int64
		var key string
		if err := rows.Scan(&id, &key); err != nil {
			rows.Close()
			return 0, err
		}
		if !keep[key] {
			del = append(del, id)
		}
	}
	rows.Close()
	n := 0
	for _, id := range del {
		if _, err := tx.Exec(`DELETE FROM `+table+` WHERE id=?`, id); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// nullable helpers
func pi(p *int) interface{} {
	if p == nil {
		return nil
	}
	return *p
}
func pb(p *bool) interface{} {
	if p == nil {
		return nil
	}
	return b2i(*p)
}
func ps(p *string) interface{} {
	if p == nil {
		return nil
	}
	return *p
}
func nz(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}

func pbi(p *bool) int {
	if p == nil {
		return 0
	}
	if *p {
		return 1
	}
	return 0
}

// --- catalog inventory + tombstones (dashboard) ---

type SourceCount struct {
	SourceID   int64
	Models     int64
	Media      int64
	Embeddings int64
}

// InventoryBySource counts rows attributed to each catalog_source_id across the
// three model tables.
func (s *Store) InventoryBySource() ([]SourceCount, error) {
	type agg struct{ models, media, emb int64 }
	m := map[int64]*agg{}
	touch := func(id int64) *agg {
		a := m[id]
		if a == nil {
			a = &agg{}
			m[id] = a
		}
		return a
	}
	q := func(sql string, scan func(*agg, int64)) {
		rows, err := s.DB.Query(sql)
		if err != nil {
			return
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			var c int64
			if rows.Scan(&id, &c) == nil {
				a := touch(id)
				scan(a, c)
			}
		}
	}
	q(`SELECT COALESCE(catalog_source_id,0), COUNT(*) FROM models GROUP BY catalog_source_id`, func(a *agg, c int64) { a.models = c })
	q(`SELECT COALESCE(catalog_source_id,0), COUNT(*) FROM media_models GROUP BY catalog_source_id`, func(a *agg, c int64) { a.media = c })
	q(`SELECT COALESCE(catalog_source_id,0), COUNT(*) FROM embedding_models GROUP BY catalog_source_id`, func(a *agg, c int64) { a.emb = c })
	out := []SourceCount{}
	for id, a := range m {
		out = append(out, SourceCount{SourceID: id, Models: a.models, Media: a.media, Embeddings: a.emb})
	}
	return out, nil
}

type Tombstone struct {
	Kind, Platform, ModelID, CreatedAt string
}

// ListTombstonesAll returns every tombstone across kinds for the dashboard.
func (s *Store) ListTombstonesAll() ([]Tombstone, error) {
	rows, err := s.DB.Query(`SELECT kind,platform,model_id,created_at FROM catalog_model_tombstones ORDER BY kind,platform,model_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Tombstone{}
	for rows.Next() {
		var t Tombstone
		if err := rows.Scan(&t.Kind, &t.Platform, &t.ModelID, &t.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// --- upstream-EOL retirement (reversible disable, distinct from user delete) ---

// RetireModel records an upstream end-of-life tombstone and disables the model's
// rows (keeping them + their overrides). It is a no-op if the model was deleted
// by the operator (a user tombstone exists). Returns rows switched off.
func (s *Store) RetireModel(platform, modelID, reason string) (int, error) {
	if reason == "" {
		reason = "retired upstream"
	}
	var userTB int
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM catalog_model_tombstones WHERE kind='chat' AND platform=? AND model_id=? AND COALESCE(source,'user')='user'`, platform, modelID).Scan(&userTB)
	if userTB > 0 {
		return 0, nil // operator deleted; do not resurrect-or-retire
	}
	if _, err := s.DB.Exec(`INSERT INTO catalog_model_tombstones(kind,platform,model_id,source,reason,created_at)
		VALUES('chat',?,?, 'upstream_eol', ?, ?)
		ON CONFLICT(kind,platform,model_id) DO UPDATE SET source='upstream_eol', reason=excluded.reason, created_at=excluded.created_at`,
		platform, modelID, reason, now()); err != nil {
		return 0, err
	}
	r, err := s.DB.Exec(`UPDATE models SET enabled=0, disabled_by_retirement=1 WHERE platform=? AND model_id=? AND enabled=1`, platform, modelID)
	if err != nil {
		return 0, err
	}
	n, _ := r.RowsAffected()
	return int(n), nil
}

// LiftRetirement re-enables a model that was switched off by upstream retirement,
// but only rows marked disabled_by_retirement (a user-disabled row stays off).
// Returns true when a retirement was actually lifted.
func (s *Store) LiftRetirement(platform, modelID string) (bool, error) {
	var n int
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM catalog_model_tombstones WHERE kind='chat' AND platform=? AND model_id=? AND source='upstream_eol'`, platform, modelID).Scan(&n)
	if n == 0 {
		return false, nil
	}
	if _, err := s.DB.Exec(`DELETE FROM catalog_model_tombstones WHERE kind='chat' AND platform=? AND model_id=? AND source='upstream_eol'`, platform, modelID); err != nil {
		return false, err
	}
	r, err := s.DB.Exec(`UPDATE models SET enabled=1, disabled_by_retirement=0 WHERE platform=? AND model_id=? AND disabled_by_retirement=1`, platform, modelID)
	if err != nil {
		return false, err
	}
	aff, _ := r.RowsAffected()
	return aff > 0, nil
}

// RetiredSet returns "platform:model" keys currently flagged as upstream-retired.
func (s *Store) RetiredSet() (map[string]bool, error) {
	rows, err := s.DB.Query(`SELECT platform, model_id FROM catalog_model_tombstones WHERE source='upstream_eol'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var p, m string
		if err := rows.Scan(&p, &m); err != nil {
			return nil, err
		}
		out[p+":"+m] = true
	}
	return out, rows.Err()
}
