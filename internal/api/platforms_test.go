package api

import (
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

func TestPlatformsList(t *testing.T) {
	k := make([]byte, 32)
	st, _ := store.Open(t.TempDir()+"/pl.db", k)
	defer st.DB.Close()
	st.DB.Exec(`INSERT INTO models(platform,model_id,enabled) VALUES('openrouter','m1',1),('openrouter','m2',1),('weird','m3',1)`)
	reg := provider.NewRegistry()
	srv := New(reg, router.New(reg, time.Second, time.Second), st, auth.NewSessions(time.Hour), "tok")
	h, _ := auth.HashPassword("pw12345678")
	st.AddUser("a@b.c", h)
	ts := httptest.NewServer(srv.Handlers())
	defer ts.Close()
	lr, _ := http.Post(ts.URL+"/api/auth/login", "application/json", strings.NewReader(`{"email":"a@b.c","password":"pw12345678"}`))
	var lt struct{ Token string }
	decodeJSON(lr.Body, &lt)
	lr.Body.Close()
	body := revealGet(t, ts.URL+"/api/platforms", lt.Token)
	if !strings.Contains(body, "openrouter") || !strings.Contains(body, "openrouter.ai/settings/keys") {
		t.Fatalf("missing openrouter signup: %s", body)
	}
	if !strings.Contains(body, "\"models\":2") {
		t.Fatalf("openrouter model count wrong: %s", body)
	}
	if !strings.Contains(body, "\"platform\":\"weird\"") {
		t.Fatalf("weird platform missing: %s", body)
	}
}
