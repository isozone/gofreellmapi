package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"strconv"
	"time"

	"gofreellmapi/internal/store"
)

func (s *Server) SetCache(enabled bool, ttl time.Duration, maxEntries int) {
	s.cacheOn = enabled
	s.cacheTTL = int64(ttl.Seconds())
	if s.cacheTTL <= 0 {
		s.cacheTTL = 300
	}
	if maxEntries > 0 {
		s.cacheMax = maxEntries
	}
}

// SetCacheEnabled toggles the cache at runtime and persists the choice.
func (s *Server) SetCacheEnabled(on bool) {
	s.cacheOn = on
	v := "0"
	if on {
		v = "1"
	}
	_ = s.st.SetSetting("cache_enabled", v)
}

// SetCacheTTLSec sets the cache TTL at runtime and persists it.
func (s *Server) SetCacheTTLSec(sec int64) {
	if sec <= 0 {
		sec = 300
	}
	s.cacheTTL = sec
	_ = s.st.SetSetting("cache_ttl_sec", strconv.FormatInt(sec, 10))
}

// UnifiedToken exposes the gateway key to the authenticated admin surface.
func (s *Server) UnifiedToken() string { return s.unifiedToken }

func cacheKey(endpoint string, raw []byte) string {
	h := sha256.New()
	h.Write([]byte(endpoint))
	h.Write([]byte{0})
	h.Write(raw)
	return hex.EncodeToString(h.Sum(nil))
}

// replay writes a cached entry to the client.
func replay(w http.ResponseWriter, e store.CacheEntry, via string) {
	if via != "" {
		w.Header().Set("X-Routed-Via", via)
	}
	w.Header().Set("Content-Type", e.ContentType)
	w.Header().Set("X-Cache", "HIT")
	w.WriteHeader(e.Status)
	_, _ = w.Write(e.Body)
}

// rec buffers a single non-stream response so it can be stored after the handler
// has produced it, while the real client still gets it once.
type rec struct {
	hdr   http.Header
	body  bytes.Buffer
	code  int
	wrote bool
}

func newRec() *rec { return &rec{hdr: http.Header{}, code: 200} }

func (r *rec) Header() http.Header         { return r.hdr }
func (r *rec) Write(b []byte) (int, error) { r.wrote = true; return r.body.Write(b) }
func (r *rec) WriteHeader(c int)           { r.code = c }

func (r *rec) flush(w http.ResponseWriter) {
	for k, vs := range r.hdr {
		for _, v := range vs {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(r.code)
	_, _ = io.Copy(w, bytes.NewReader(r.body.Bytes()))
}

// cached runs fn against a buffered writer for cacheable non-stream responses;
// on hit it serves the cache and never calls fn.
func (s *Server) cached(w http.ResponseWriter, endpoint string, raw []byte, fn func(ww http.ResponseWriter)) {
	key := cacheKey(endpoint, raw)
	if s.cacheOn {
		if e, hit := s.st.CacheGet(key); hit {
			replay(w, e, "")
			return
		}
		rw := newRec()
		fn(rw)
		if rw.code == 200 && rw.body.Len() > 0 {
			_ = s.st.CacheSet(key, endpoint, "", rw.code, rw.hdr.Get("Content-Type"), rw.body.Bytes(), s.cacheTTL)
			s.trimCache()
			rw.hdr.Set("X-Cache", "MISS")
		}
		rw.flush(w)
		return
	}
	fn(w)
}

func (s *Server) cacheStats(w http.ResponseWriter, r *http.Request) {
	st, err := s.st.CacheStats()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	st["enabled"] = s.cacheOn
	st["ttl_sec"] = s.cacheTTL
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) cachePurge(w http.ResponseWriter, r *http.Request) {
	all := r.URL.Query().Get("all") == "1"
	var err error
	var purged int64
	if all {
		err = s.st.CacheClear()
	} else {
		purged, err = s.st.CachePurgeExpired()
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "scope": map[bool]string{true: "all", false: "expired"}[all], "purged_expired": purged})
}

func (s *Server) trimCache() {
	if s.cacheMax <= 0 {
		return
	}
	var n int64
	_ = s.st.DB.QueryRow(`SELECT COUNT(*) FROM response_cache`).Scan(&n)
	if n > int64(s.cacheMax) {
		_, _ = s.st.DB.Exec(`DELETE FROM response_cache WHERE key IN (
			SELECT key FROM response_cache ORDER BY expires_at ASC LIMIT ?)`, n-int64(s.cacheMax))
	}
}
