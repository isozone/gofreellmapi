package api

import (
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gofreellmapi/internal/auth"
	"gofreellmapi/internal/provider"
	"gofreellmapi/internal/router"
	"gofreellmapi/internal/store"
)

func jsonReader(s string) io.Reader { return strings.NewReader(s) }

func TestCacheStoreTTL(t *testing.T) {
	k, _ := hex.DecodeString("0600000000000000000000000000000000000000000000000000000000000006")
	st, err := store.Open(t.TempDir()+"/cache.db", k)
	if err != nil {
		t.Fatal(err)
	}
	defer st.DB.Close()

	if _, ok := st.CacheGet("missing"); ok {
		t.Fatal("unexpected hit")
	}
	if err := st.CacheSet("x", "chat", "m", 200, "application/json", []byte(`{"a":1}`), 60); err != nil {
		t.Fatal(err)
	}
	e, ok := st.CacheGet("x")
	if !ok || e.Status != 200 || string(e.Body) != `{"a":1}` {
		t.Fatalf("bad hit: %+v ok=%v", e, ok)
	}
	// expired (ttl negative) => miss and removed
	if err := st.CacheSet("y", "chat", "m", 200, "application/json", []byte(`z`), -1); err != nil {
		t.Fatal(err)
	}
	if _, ok := st.CacheGet("y"); ok {
		t.Fatal("expired entry returned")
	}
	stats, _ := st.CacheStats()
	if stats["entries"].(int64) != 1 || stats["live"].(int64) != 1 {
		t.Fatalf("stats after expiry: %+v", stats)
	}
}

// countingUpstream serves chat and reports how many times it was actually hit.
func countingUpstream() (*httptest.Server, *int64) {
	var n int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&n, 1)
		w.Write([]byte(`{"id":"u","choices":[{"index":0,"message":{"role":"assistant","content":"cached"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":2,"total_tokens":3}}`))
	}))
	return srv, &n
}

func TestCacheChatHit(t *testing.T) {
	k, _ := hex.DecodeString("0700000000000000000000000000000000000000000000000000000000000007")
	st, _ := store.Open(t.TempDir()+"/c.db", k)
	t.Cleanup(func() { st.DB.Close() })
	up, hits := countingUpstream()
	t.Cleanup(up.Close)
	reg := provider.NewRegistry()
	reg.Add(provider.NewOpenAICompat("test", "m", up.URL+"/v1", "key", 10*time.Second, 16))
	tok, _ := st.EnsureUnifiedToken()
	srv := New(reg, router.New(reg, 5*time.Second, 10*time.Second), st, auth.NewSessions(time.Hour), tok)
	srv.SetCache(true, 60*time.Second, 1000)
	ts := httptest.NewServer(srv.Handlers())
	t.Cleanup(ts.Close)

	body := `{"model":"m","messages":[{"role":"user","content":"same"}]}`
	do := func() string {
		req, _ := http.NewRequest("POST", ts.URL+"/v1/chat/completions", jsonReader(body))
		req.Header.Set("Authorization", "Bearer "+tok)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		io.Copy(io.Discard, resp.Body)
		return resp.Header.Get("X-Cache")
	}
	if c := do(); c != "MISS" {
		t.Fatalf("first call X-Cache=%q want MISS", c)
	}
	if atomic.LoadInt64(hits) != 1 {
		t.Fatalf("upstream hits=%d want 1", *hits)
	}
	if c := do(); c != "HIT" {
		t.Fatalf("second call X-Cache=%q want HIT", c)
	}
	if atomic.LoadInt64(hits) != 1 {
		t.Fatalf("cached call should not hit upstream; hits=%d", *hits)
	}
	// different body => miss + new upstream call
	diff := `{"model":"m","messages":[{"role":"user","content":"other"}]}`
	if c := func() string {
		req, _ := http.NewRequest("POST", ts.URL+"/v1/chat/completions", jsonReader(diff))
		req.Header.Set("Authorization", "Bearer "+tok)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		io.Copy(io.Discard, resp.Body)
		return resp.Header.Get("X-Cache")
	}(); c != "MISS" {
		t.Fatalf("different body X-Cache=%q want MISS", c)
	}
	if atomic.LoadInt64(hits) != 2 {
		t.Fatalf("upstream hits=%d want 2", *hits)
	}
	stats, _ := st.CacheStats()
	if stats["entries"].(int64) != 2 {
		t.Fatalf("cache entries=%v want 2", stats["entries"])
	}
}
