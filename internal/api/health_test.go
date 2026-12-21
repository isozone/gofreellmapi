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

func TestHealthCheckAll(t *testing.T) {
	var gotAuth string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		if strings.HasSuffix(r.URL.Path, "/models") {
			w.Write([]byte(`{"data":[]}`))
			return
		}
		w.WriteHeader(404)
	}))
	defer up.Close()
	k, _ := hex.DecodeString("0f00000000000000000000000000000000000000000000000000000000000000f")
	st, _ := store.Open(t.TempDir()+"/h.db", k)
	defer st.DB.Close()
	st.AddProvider("groq", "Groq", up.URL+"/v1", 60000)
	st.AddKey("groq", "k", "realkey", "")
	reg := provider.NewRegistry()
	srv := New(reg, router.New(reg, time.Second, time.Second), st, auth.NewSessions(time.Hour), "tok")
	ts := httptest.NewServer(srv.Handlers())
	defer ts.Close()

	sess := "s"
	// create a user + session to pass the session guard
	h, _ := auth.HashPassword("pw12345678")
	st.AddUser("a@b.c", h)
	lr, _ := http.Post(ts.URL+"/api/login", "application/json", strings.NewReader(`{"email":"a@b.c","password":"`+"pw12345678"+`"}`))
	var lt struct{ Token string }
	decodeJSON(lr.Body, &lt)
	lr.Body.Close()
	sess = lt.Token

	// check-all
	req, _ := http.NewRequest("POST", ts.URL+"/api/health/check-all", nil)
	req.Header.Set("Authorization", "Bearer "+sess)
	resp, _ := http.DefaultClient.Do(req)
	var cr struct {
		Result  map[string]int `json:"result"`
		Checked int            `json:"checked"`
	}
	decodeJSON(resp.Body, &cr)
	resp.Body.Close()
	if cr.Checked != 1 || cr.Result["healthy"] != 1 {
		t.Fatalf("check-all: %+v auth=%q", cr, gotAuth)
	}
	if gotAuth != "Bearer realkey" {
		t.Fatalf("probe auth: %q", gotAuth)
	}
	// health list shows healthy
	hreq, _ := http.NewRequest("GET", ts.URL+"/api/health", nil)
	hreq.Header.Set("Authorization", "Bearer "+sess)
	hresp, _ := http.DefaultClient.Do(hreq)
	body := readAll(hresp.Body)
	hresp.Body.Close()
	if !strings.Contains(body, "healthy") {
		t.Fatalf("health list: %s", body)
	}
}

func decodeJSON(r interface{ Read([]byte) (int, error) }, v any) {
	b, _ := io.ReadAll(r)
	_ = json.Unmarshal(b, v)
}
func readAll(r interface{ Read([]byte) (int, error) }) string {
	b, _ := io.ReadAll(r)
	return string(b)
}
