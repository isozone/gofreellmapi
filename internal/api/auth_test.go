package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"encoding/hex"
	"gofreellmapi/internal/auth"
	"gofreellmapi/internal/provider"
	"gofreellmapi/internal/router"
	"gofreellmapi/internal/store"
)

func newAuthServer(t *testing.T) (*http.Client, string, *store.Store) {
	k, _ := hex.DecodeString("0d00000000000000000000000000000000000000000000000000000000000000d")
	st, _ := store.Open(t.TempDir()+"/a.db", k)
	t.Cleanup(func() { st.DB.Close() })
	reg := provider.NewRegistry()
	srv := New(reg, router.New(reg, time.Second, time.Second), st, auth.NewSessions(time.Hour), "tok")
	ts := httptest.NewServer(srv.Handlers())
	t.Cleanup(ts.Close)
	return http.DefaultClient, ts.URL, st
}

func TestAuthFlow(t *testing.T) {
	const pw = "super-secret-pw"
	setupBody := `{"email":"owner@x.io","password":"` + pw + `"}`
	loginBody := `{"email":"owner@x.io","password":"` + pw + `"}`
	badBody := `{"email":"owner@x.io","password":"` + "wrong-pw-123" + `"}`
	hc, base, st := newAuthServer(t)
	// status: needs setup
	sr, _ := hc.Get(base + "/api/auth/status")
	var status map[string]any
	json.NewDecoder(sr.Body).Decode(&status)
	sr.Body.Close()
	if status["needsSetup"] != true {
		t.Fatalf("expected needsSetup: %+v", status)
	}
	// setup (loopback)
	resp, _ := hc.Post(base+"/api/auth/setup", "application/json", strings.NewReader(setupBody))
	var tok struct{ Token string }
	json.NewDecoder(resp.Body).Decode(&tok)
	resp.Body.Close()
	if tok.Token == "" {
		t.Fatal("setup returned no token")
	}
	// status authenticated with token
	req, _ := http.NewRequest("GET", base+"/api/auth/status", nil)
	req.Header.Set("Authorization", "Bearer "+tok.Token)
	sr2, _ := hc.Do(req)
	var st2 map[string]any
	json.NewDecoder(sr2.Body).Decode(&st2)
	sr2.Body.Close()
	if st2["authenticated"] != true || st2["email"] != "owner@x.io" {
		t.Fatalf("authed status: %+v", st2)
	}
	// login again
	lr, _ := hc.Post(base+"/api/auth/login", "application/json", strings.NewReader(loginBody))
	var lt struct{ Token string }
	json.NewDecoder(lr.Body).Decode(&lt)
	lr.Body.Close()
	if lt.Token == "" {
		t.Fatal("login failed")
	}
	// bad login
	br, _ := hc.Post(base+"/api/auth/login", "application/json", strings.NewReader(badBody))
	if br.StatusCode != 401 {
		t.Fatalf("bad login = %d", br.StatusCode)
	}
	br.Body.Close()
	_ = st
}
