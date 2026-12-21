package api

import (
	"encoding/hex"
	"encoding/json"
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

func newTestServer(t *testing.T) (*httptest.Server, string) {
	k, _ := hex.DecodeString("0000000000000000000000000000000000000000000000000000000000000001")
	st, err := store.Open(t.TempDir()+"/t.db", k)
	if err != nil {
		t.Fatal(err)
	}
	hash, _ := auth.HashPassword("correct-horse")
	if _, err := st.AddUser("admin@local", hash); err != nil {
		t.Fatal(err)
	}
	tok, _ := st.EnsureUnifiedToken()
	srv := New(provider.NewRegistry(), router.New(provider.NewRegistry(), 12*time.Second, 20*time.Second), st, auth.NewSessions(time.Hour), tok)
	ts := httptest.NewServer(srv.Handlers())
	t.Cleanup(ts.Close)
	return ts, tok
}

func post(t *testing.T, url, body string) int {
	resp, err := http.Post(url, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	return resp.StatusCode
}

func TestLoginGoodBad(t *testing.T) {
	ts, _ := newTestServer(t)
	if c := post(t, ts.URL+"/api/login", `{"email":"admin@local","password":"correct-horse"}`); c != 200 {
		t.Fatalf("good login = %d, want 200", c)
	}
	if c := post(t, ts.URL+"/api/login", `{"email":"admin@local","password":"nope"}`); c != 401 {
		t.Fatalf("bad login = %d, want 401", c)
	}
}

func TestUnifiedGuard(t *testing.T) {
	ts, tok := newTestServer(t)
	r1, err := http.Get(ts.URL + "/v1/models")
	if err != nil {
		t.Fatal(err)
	}
	defer r1.Body.Close()
	if r1.StatusCode != 401 {
		t.Fatalf("no-token /v1/models = %d, want 401", r1.StatusCode)
	}
	req, _ := http.NewRequest("GET", ts.URL+"/v1/models", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	r2, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r2.Body.Close()
	if r2.StatusCode != 200 {
		t.Fatalf("token /v1/models = %d, want 200", r2.StatusCode)
	}
	var v map[string]any
	_ = json.NewDecoder(r2.Body).Decode(&v)
}
