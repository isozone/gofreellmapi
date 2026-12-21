package store

import "database/sql"

type CacheEntry struct {
	Status      int
	ContentType string
	Body        []byte
}

// CacheGet returns a live (non-expired) entry. Expired rows are deleted on read.
func (s *Store) CacheGet(key string) (CacheEntry, bool) {
	var e CacheEntry
	var exp int64
	err := s.DB.QueryRow(`SELECT status,content_type,body,expires_at FROM response_cache WHERE key=?`, key).
		Scan(&e.Status, &e.ContentType, &e.Body, &exp)
	if err == sql.ErrNoRows {
		return e, false
	}
	if err != nil {
		return e, false
	}
	if exp < timeNowUnix() {
		_, _ = s.DB.Exec(`DELETE FROM response_cache WHERE key=?`, key)
		return e, false
	}
	_, _ = s.DB.Exec(`UPDATE response_cache SET hits=hits+1 WHERE key=?`, key)
	return e, true
}

func (s *Store) CacheSet(key, endpoint, model string, status int, contentType string, body []byte, ttlSec int64) error {
	if contentType == "" {
		contentType = "application/json"
	}
	now := timeNowUnix()
	_, err := s.DB.Exec(`INSERT INTO response_cache(key,endpoint,model,status,content_type,body,created_at,expires_at,hits)
		VALUES(?,?,?,?,?,?,?,?,0)
		ON CONFLICT(key) DO UPDATE SET status=excluded.status,content_type=excluded.content_type,body=excluded.body,
		created_at=excluded.created_at,expires_at=excluded.expires_at`,
		key, endpoint, model, status, contentType, body, now, now+ttlSec)
	return err
}

func (s *Store) CachePurgeExpired() (int64, error) {
	r, err := s.DB.Exec(`DELETE FROM response_cache WHERE expires_at < ?`, timeNowUnix())
	if err != nil {
		return 0, err
	}
	n, _ := r.RowsAffected()
	return n, nil
}

func (s *Store) CacheClear() error {
	_, err := s.DB.Exec(`DELETE FROM response_cache`)
	return err
}

func (s *Store) CacheStats() (map[string]any, error) {
	var total, live int64
	var hits int64
	var bytes int64
	now := timeNowUnix()
	_ = s.DB.QueryRow(`SELECT COUNT(*), COALESCE(SUM(hits),0), COALESCE(SUM(LENGTH(body)),0) FROM response_cache`).Scan(&total, &hits, &bytes)
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM response_cache WHERE expires_at >= ?`, now).Scan(&live)
	return map[string]any{"entries": total, "live": live, "expired": total - live, "hits": hits, "bytes": bytes}, nil
}

func timeNowUnix() int64 {
	return unixNow()
}
