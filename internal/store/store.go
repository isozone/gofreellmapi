package store

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

type Store struct {
	DB     *sql.DB
	path   string // db file path (for VACUUM INTO backups)
	encKey []byte // 32 bytes, for api-key encryption at rest
}

// Open opens (or creates) a SQLite DB with WAL + busy_timeout and runs migrations.
func Open(path string, encKey []byte) (*Store, error) {
	if len(encKey) != 32 {
		return nil, fmt.Errorf("encKey must be 32 bytes, got %d", len(encKey))
	}
	// Ensure the DB's parent directory exists (containers may not pre-create it).
	if d := filepath.Dir(path); d != "" && d != "." {
		if err := os.MkdirAll(d, 0o750); err != nil {
			return nil, fmt.Errorf("mkdir db dir %s: %w", d, err)
		}
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	// WAL allows concurrent readers; a single writer is serialised by SQLite and
	// busy_timeout. A >1 pool is required because Go (unlike the single-threaded
	// Node original) can issue nested reads, and because a long sync transaction
	// must not starve the /v1 data-plane reads.
	db.SetMaxOpenConns(8)
	for _, p := range []string{"PRAGMA journal_mode=WAL", "PRAGMA busy_timeout=8000", "PRAGMA foreign_keys=ON"} {
		if _, err := db.Exec(p); err != nil {
			db.Close()
			return nil, err
		}
	}
	s := &Store{DB: db, path: path, encKey: encKey}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	// Lightweight column migrations (CREATE IF NOT EXISTS won't alter existing DBs).
	s.addColumn("api_keys", "last_checked_at", "TEXT")
	s.addColumn("api_keys", "monthly_request_cap", "INTEGER NOT NULL DEFAULT 0")
	s.addColumn("api_keys", "monthly_token_cap", "INTEGER NOT NULL DEFAULT 0")
	s.addColumn("catalog_model_tombstones", "source", "TEXT NOT NULL DEFAULT 'user'")
	s.addColumn("catalog_model_tombstones", "reason", "TEXT")
	s.addColumn("models", "disabled_by_retirement", "INTEGER NOT NULL DEFAULT 0")
	s.addColumn("api_keys", "proxy_nonce", "BLOB")
	s.addColumn("api_keys", "proxy_ct", "BLOB")
	// P3: per-key RPM/RPD/TPM/TPD rate limit columns.
	s.addColumn("api_keys", "rpm_limit", "INTEGER")
	s.addColumn("api_keys", "rpd_limit", "INTEGER")
	s.addColumn("api_keys", "tpm_limit", "INTEGER")
	s.addColumn("api_keys", "tpd_limit", "INTEGER")
	return s, nil
}

// addColumn adds a column if missing, tolerating the duplicate-column error.
func (s *Store) addColumn(table, col, typ string) {
	_, _ = s.DB.Exec("ALTER TABLE " + table + " ADD COLUMN " + col + " " + typ)
}

func (s *Store) migrate() error {
	for _, q := range []string{
		`CREATE TABLE IF NOT EXISTS users (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			email TEXT NOT NULL UNIQUE, password_hash TEXT NOT NULL, created_at TEXT NOT NULL);`,
		`CREATE TABLE IF NOT EXISTS providers (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			platform TEXT NOT NULL, name TEXT NOT NULL, base_url TEXT NOT NULL,
			timeout_ms INTEGER NOT NULL DEFAULT 60000, enabled INTEGER NOT NULL DEFAULT 1,
			UNIQUE(platform, base_url));`,
		`CREATE TABLE IF NOT EXISTS api_keys (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			platform TEXT NOT NULL, label TEXT, key_nonce BLOB NOT NULL, key_ct BLOB NOT NULL,
			base_url TEXT, status TEXT NOT NULL DEFAULT 'unknown', last_checked_at TEXT,
			enabled INTEGER NOT NULL DEFAULT 1, created_at TEXT NOT NULL);`,
		`CREATE TABLE IF NOT EXISTS models (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			platform TEXT NOT NULL, model_id TEXT NOT NULL, display_name TEXT NOT NULL DEFAULT '',
			intelligence_rank INTEGER NOT NULL DEFAULT 0, speed_rank INTEGER NOT NULL DEFAULT 0,
			size_label TEXT NOT NULL DEFAULT '',
			rpm_limit INTEGER, rpd_limit INTEGER, tpm_limit INTEGER, tpd_limit INTEGER,
			monthly_token_budget TEXT NOT NULL DEFAULT '', context_window INTEGER,
			supports_vision INTEGER NOT NULL DEFAULT 0, supports_tools INTEGER NOT NULL DEFAULT 0,
			enabled INTEGER NOT NULL DEFAULT 1, source TEXT NOT NULL DEFAULT 'catalog',
			catalog_source_id INTEGER, priority INTEGER NOT NULL DEFAULT 0,
			UNIQUE(platform, model_id));`,
		`CREATE TABLE IF NOT EXISTS media_models (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			platform TEXT NOT NULL, model_id TEXT NOT NULL, display_name TEXT NOT NULL DEFAULT '',
			modality TEXT NOT NULL, priority INTEGER NOT NULL DEFAULT 0,
			enabled INTEGER NOT NULL DEFAULT 1, quota_label TEXT NOT NULL DEFAULT '',
			meta_json TEXT, source TEXT NOT NULL DEFAULT 'catalog', catalog_source_id INTEGER,
			UNIQUE(platform, model_id, modality));`,
		`CREATE TABLE IF NOT EXISTS embedding_models (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			family TEXT NOT NULL, platform TEXT NOT NULL, model_id TEXT NOT NULL,
			display_name TEXT NOT NULL DEFAULT '', dimensions INTEGER NOT NULL DEFAULT 0,
			max_input_tokens INTEGER, priority INTEGER NOT NULL DEFAULT 0,
			enabled INTEGER NOT NULL DEFAULT 1, quota_label TEXT NOT NULL DEFAULT '',
			rpm_limit INTEGER, rpd_limit INTEGER, tpm_limit INTEGER, tpd_limit INTEGER,
			source TEXT NOT NULL DEFAULT 'catalog', catalog_source_id INTEGER,
			UNIQUE(platform, model_id));`,
		`CREATE TABLE IF NOT EXISTS quirks (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			slug TEXT NOT NULL UNIQUE, title TEXT NOT NULL, body TEXT NOT NULL DEFAULT '',
			severity TEXT NOT NULL DEFAULT 'info', created_at_ms INTEGER NOT NULL, updated_at_ms INTEGER NOT NULL);`,
		`CREATE TABLE IF NOT EXISTS quirk_targets (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			quirk_id INTEGER NOT NULL REFERENCES quirks(id) ON DELETE CASCADE,
			platform TEXT, model_glob TEXT);`,
		`CREATE TABLE IF NOT EXISTS catalog_model_tombstones (
			kind TEXT NOT NULL, platform TEXT NOT NULL, model_id TEXT NOT NULL,
			created_at TEXT NOT NULL,
			PRIMARY KEY(kind, platform, model_id));`,
		`CREATE TABLE IF NOT EXISTS catalog_sources (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL, base_url TEXT NOT NULL, public_key TEXT,
			priority INTEGER NOT NULL DEFAULT 0, enabled INTEGER NOT NULL DEFAULT 1,
			last_sync_at TEXT, last_version TEXT, last_error TEXT,
			UNIQUE(base_url));`,
		`CREATE TABLE IF NOT EXISTS requests (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			platform TEXT NOT NULL DEFAULT '', model_id TEXT NOT NULL DEFAULT '',
			key_id INTEGER, status TEXT NOT NULL, input_tokens INTEGER NOT NULL DEFAULT 0,
			output_tokens INTEGER NOT NULL DEFAULT 0, latency_ms INTEGER NOT NULL DEFAULT 0,
			error TEXT, created_at TEXT NOT NULL);`,
		`CREATE INDEX IF NOT EXISTS idx_requests_created ON requests(created_at);`,
		`CREATE TABLE IF NOT EXISTS video_jobs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			job_id TEXT NOT NULL UNIQUE, platform TEXT NOT NULL DEFAULT '', model_id TEXT NOT NULL DEFAULT '',
			upstream_id TEXT NOT NULL DEFAULT '', status TEXT NOT NULL DEFAULT 'queued',
			result_url TEXT NOT NULL DEFAULT '', error TEXT NOT NULL DEFAULT '',
			request_json TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL, updated_at TEXT NOT NULL);`,
		`CREATE TABLE IF NOT EXISTS response_cache (
			key TEXT PRIMARY KEY, endpoint TEXT NOT NULL DEFAULT '', model TEXT NOT NULL DEFAULT '',
			status INTEGER NOT NULL DEFAULT 200, content_type TEXT NOT NULL DEFAULT 'application/json',
			body BLOB NOT NULL, created_at INTEGER NOT NULL, expires_at INTEGER NOT NULL, hits INTEGER NOT NULL DEFAULT 0);`,
		`CREATE INDEX IF NOT EXISTS idx_cache_expires ON response_cache(expires_at);`,
		`CREATE TABLE IF NOT EXISTS profiles (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL UNIQUE, emoji TEXT NOT NULL DEFAULT '', color TEXT NOT NULL DEFAULT '#6366f1',
			auto_sort TEXT, sort_order INTEGER NOT NULL DEFAULT 0, is_favorite INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL);`,
		`CREATE TABLE IF NOT EXISTS profile_models (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			profile_id INTEGER NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
			model_db_id INTEGER NOT NULL REFERENCES models(id) ON DELETE CASCADE,
			priority INTEGER NOT NULL, enabled INTEGER NOT NULL DEFAULT 1,
			UNIQUE(profile_id, model_db_id));`,
		`CREATE TABLE IF NOT EXISTS settings (key TEXT PRIMARY KEY, value TEXT NOT NULL);`,
		// Server-log persistence: only warn/error rows are durable. The id is
		// assigned by the logx ring, not by SQLite, so it is NOT an autoincrement.
		`CREATE TABLE IF NOT EXISTS server_logs (
			id INTEGER NOT NULL, ts TEXT NOT NULL, level TEXT NOT NULL,
			source TEXT NOT NULL DEFAULT '', provider TEXT NOT NULL DEFAULT '',
			model TEXT NOT NULL DEFAULT '', event TEXT NOT NULL DEFAULT '',
			request_id TEXT NOT NULL DEFAULT '', message TEXT NOT NULL,
			PRIMARY KEY(id));`,
		`CREATE INDEX IF NOT EXISTS idx_server_logs_level ON server_logs(level);`,
	} {
		if _, err := s.DB.Exec(q); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	return nil
}

// --- settings ---
func (s *Store) SetSetting(k, v string) error {
	_, err := s.DB.Exec(`INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, k, v)
	return err
}
func (s *Store) GetSetting(k string) (string, bool) {
	var v string
	err := s.DB.QueryRow(`SELECT value FROM settings WHERE key=?`, k).Scan(&v)
	return v, err == nil
}

// --- users ---
func (s *Store) AddUser(email, passwordHash string) (int64, error) {
	r, err := s.DB.Exec(`INSERT INTO users(email,password_hash,created_at) VALUES(?,?,?) ON CONFLICT(email) DO NOTHING`, email, passwordHash, now())
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}
func (s *Store) GetUserByEmail(email string) (id int64, hash string, ok bool, err error) {
	err = s.DB.QueryRow(`SELECT id,password_hash FROM users WHERE email=?`, email).Scan(&id, &hash)
	if err == sql.ErrNoRows {
		return 0, "", false, nil
	}
	if err != nil {
		return 0, "", false, err
	}
	return id, hash, true, nil
}

// --- providers ---
func (s *Store) AddProvider(platform, name, baseURL string, timeoutMS int) error {
	_, err := s.DB.Exec(`INSERT INTO providers(platform,name,base_url,timeout_ms) VALUES(?,?,?,?) ON CONFLICT(platform,base_url) DO UPDATE SET name=excluded.name, timeout_ms=excluded.timeout_ms`, platform, name, baseURL, timeoutMS)
	return err
}

type ProviderRow struct {
	ID, TimeoutMS, Enabled  int64
	Platform, Name, BaseURL string
}

func (s *Store) ListProviders() ([]ProviderRow, error) {
	rows, err := s.DB.Query(`SELECT id,platform,name,base_url,timeout_ms,enabled FROM providers WHERE enabled=1 ORDER BY id`)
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

// --- api keys (encrypted at rest) ---
func (s *Store) AddKey(platform, label, plaintext, baseURL string) (int64, error) {
	nonce, ct, err := Encrypt(s.encKey, plaintext)
	if err != nil {
		return 0, err
	}
	r, err := s.DB.Exec(`INSERT INTO api_keys(platform,label,key_nonce,key_ct,base_url,created_at) VALUES(?,?,?,?,?,?)`, platform, label, nonce, ct, baseURL, now())
	if err != nil {
		return 0, err
	}
	id, err := r.LastInsertId()
	return id, err
}

// SetKeySecret re-encrypts and stores a new secret for an existing key.
func (s *Store) SetKeySecret(id int64, plaintext string) error {
	nonce, ct, err := Encrypt(s.encKey, plaintext)
	if err != nil {
		return err
	}
	_, err = s.DB.Exec(`UPDATE api_keys SET key_nonce=?, key_ct=? WHERE id=?`, nonce, ct, id)
	return err
}

type KeyRow struct {
	ID       int64
	Platform string
	Label    string
	BaseURL  string
	Status   string
	Enabled  int
}

func (s *Store) ListKeys(platform string) ([]KeyRow, error) {
	rows, err := s.DB.Query(`SELECT id,platform,COALESCE(label,''),COALESCE(base_url,''),status,enabled FROM api_keys WHERE platform=? AND enabled=1 ORDER BY id`, platform)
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
func (s *Store) DecryptKey(id int64) (string, error) {
	var nonce, ct []byte
	if err := s.DB.QueryRow(`SELECT key_nonce,key_ct FROM api_keys WHERE id=?`, id).Scan(&nonce, &ct); err != nil {
		return "", err
	}
	return Decrypt(s.encKey, nonce, ct)
}

// --- models ---
func (s *Store) AddModel(platform, modelID, displayName string, ctxWindow, rpm, priority int, vision, tools bool) error {
	_, err := s.DB.Exec(`INSERT INTO models(platform,model_id,display_name,context_window,rpm_limit,priority,supports_vision,supports_tools,enabled)
		VALUES(?,?,?,?,?,?,?, ?,1) ON CONFLICT(platform,model_id) DO UPDATE SET display_name=excluded.display_name, context_window=excluded.context_window, rpm_limit=excluded.rpm_limit, priority=excluded.priority`,
		platform, modelID, displayName, ctxWindow, rpm, priority, b2i(vision), b2i(tools))
	return err
}

type ModelRow struct {
	Platform, ModelID, DisplayName              string
	ContextWindow, RPM, Priority, Vision, Tools int
	IntelligenceRank                            int
}

// ListEnabledModels returns enabled chat models. Ordering is resolved by the
// router/caller (fallback priority within a model_id, quality rank across
// models for 'auto'); here we return a stable base order.
func (s *Store) ListEnabledModels() ([]ModelRow, error) {
	rows, err := s.DB.Query(`SELECT platform,model_id,COALESCE(display_name,''),COALESCE(context_window,0),COALESCE(rpm_limit,0),priority,supports_vision,supports_tools,COALESCE(intelligence_rank,0) FROM models WHERE enabled=1 ORDER BY priority, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ModelRow{}
	for rows.Next() {
		var m ModelRow
		if err := rows.Scan(&m.Platform, &m.ModelID, &m.DisplayName, &m.ContextWindow, &m.RPM, &m.Priority, &m.Vision, &m.Tools, &m.IntelligenceRank); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// --- unified token ---
func (s *Store) EnsureUnifiedToken() (string, error) {
	if v, ok := s.GetSetting("unified_token"); ok {
		return v, nil
	}
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	tok := "gofreellmapi-" + hex.EncodeToString(b)
	if err := s.SetSetting("unified_token", tok); err != nil {
		return "", err
	}
	return tok, nil
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}
func now() string { return time.Now().UTC().Format("2006-01-02 15:04:05") }

func timeNowMs() int64 { return time.Now().UnixMilli() }

func unixNow() int64 { return time.Now().Unix() }

func cutoffUTC(days int) string {
	return time.Now().UTC().Add(-24 * time.Duration(days) * time.Hour).Format("2006-01-02 15:04:05")
}

// UserCount returns the number of dashboard accounts.
func (s *Store) UserCount() int {
	var n int
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n)
	return n
}

// GetUserEmail returns the email for a user id (empty if absent).
func (s *Store) GetUserEmail(id int64) string {
	var e string
	_ = s.DB.QueryRow(`SELECT email FROM users WHERE id=?`, id).Scan(&e)
	return e
}

// SetPassword replaces a user's password hash.
func (s *Store) SetPassword(email, hash string) error {
	_, err := s.DB.Exec(`UPDATE users SET password_hash=? WHERE email=?`, hash, email)
	return err
}

// RegenerateUnifiedToken mints a fresh gateway token, replacing the stored one.
func (s *Store) RegenerateUnifiedToken() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	tok := "gofreellmapi-" + hex.EncodeToString(b)
	if err := s.SetSetting("unified_token", tok); err != nil {
		return "", err
	}
	return tok, nil
}

// GetUserByID returns a user's email + password hash by id.
func (s *Store) GetUserByID(id int64) (email, hash string, ok bool) {
	err := s.DB.QueryRow(`SELECT email,password_hash FROM users WHERE id=?`, id).Scan(&email, &hash)
	if err != nil {
		return "", "", false
	}
	return email, hash, true
}
