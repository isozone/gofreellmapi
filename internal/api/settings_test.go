package api

import (
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gofreellmapi/internal/auth"
	"gofreellmapi/internal/provider"
	"gofreellmapi/internal/router"
	"gofreellmapi/internal/store"
)

func TestSettingsCacheToggle(t *testing.T) {
	k, _ := hex.DecodeString("0b00000000000000000000000000000000000000000000000000000000000000b")
	st, _ := store.Open(t.TempDir()+"/s.db", k)
	defer st.DB.Close()
	const pw = "pw12345678"
	hash, _ := auth.HashPassword(pw)
	st.AddUser("admin@local", hash)
	reg := provider.NewRegistry()
	srv := New(reg, router.New(reg, 5*time.Second, 10*time.Second), st, auth.NewSessions(time.Hour), "tok")
	srv.SetCache(true, 300*time.Second, 1000)
	ts := httptest.NewServer(srv.Handlers())
	defer ts.Close()

	// login -> session token
	lr, _ := http.Post(ts.URL+"/api/login", "application/json", strings.NewReader("{\"email\":\"admin@local\",\"password\":\""+pw+"\"}"))
	body, _ := io.ReadAll(lr.Body)
	lr.Body.Close()
	var login struct{ Token string }
	json.Unmarshal(body, &login)
	if login.Token == "" {
		t.Fatal("no session")
	}
	do := func(method, path, in string) (int, []byte) {
		var rd io.Reader
		if in != "" {
			rd = strings.NewReader(in)
		}
		req, _ := http.NewRequest(method, ts.URL+path, rd)
		req.Header.Set("Authorization", "Bearer "+login.Token)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, b
	}
	// GET reflects initial on
	code, b := do("GET", "/api/settings", "")
	if code != 200 {
		t.Fatalf("get = %d: %s", code, b)
	}
	var g struct {
		CacheEnabled bool           `json:"cache_enabled"`
		Counts       map[string]int `json:"counts"`
	}
	json.Unmarshal(b, &g)
	if !g.CacheEnabled {
		t.Fatalf("expected cache on initially: %s", b)
	}
	// toggle off
	code, _ = do("POST", "/api/settings", `{"cache_enabled":false,"cache_ttl_sec":120}`)
	if code != 200 {
		t.Fatalf("post = %d", code)
	}
	// GET again off + persisted
	_, b = do("GET", "/api/settings", "")
	var g2 struct {
		CacheEnabled bool  `json:"cache_enabled"`
		CacheTTLSec  int64 `json:"cache_ttl_sec"`
	}
	json.Unmarshal(b, &g2)
	if g2.CacheEnabled || g2.CacheTTLSec != 120 {
		t.Fatalf("after toggle: enabled=%v ttl=%d", g2.CacheEnabled, g2.CacheTTLSec)
	}
	if v, ok := st.GetSetting("cache_enabled"); !ok || v != "0" {
		t.Fatalf("not persisted: %q", v)
	}
}
