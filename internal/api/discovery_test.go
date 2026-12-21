package api

import (
	"fmt"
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

func authPost(t *testing.T, url, sess, body string) string {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+sess)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	return readAll(resp.Body)
}

func TestDiscoverAndRegisterAndClassify(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/models") {
			w.Write([]byte(`{"data":[{"id":"gpt-4o"},{"id":"text-embedding-3"},{"id":"whisper-1"},{"id":"flux-schnell"},{"id":"gpt-4o"}]}`))
			return
		}
		w.WriteHeader(500)
	}))
	defer up.Close()
	k := make([]byte, 32)
	st, _ := store.Open(t.TempDir()+"/d.db", k)
	defer st.DB.Close()
	st.AddProvider("groq", "Groq", up.URL+"/v1", 60000)
	reg := provider.NewRegistry()
	rt := router.New(reg, time.Second, time.Second)
	srv := New(reg, rt, st, auth.NewSessions(time.Hour), "tok")
	h, _ := auth.HashPassword("pw12345678")
	st.AddUser("a@b.c", h)
	ts := httptest.NewServer(srv.Handlers())
	defer ts.Close()
	lr, _ := http.Post(ts.URL+"/api/auth/login", "application/json", strings.NewReader(`{"email":"a@b.c","password":"pw12345678"}`))
	var lt struct{ Token string }
	decodeJSON(lr.Body, &lt)
	lr.Body.Close()
	sess := lt.Token
	if sess == "" {
		t.Fatal("no session")
	}

	if classifyKind("text-embedding-3") != "embedding" || classifyKind("whisper-1") != "audio" || classifyKind("flux-schnell") != "image" || classifyKind("gpt-4o") != "chat" {
		t.Fatal("classify wrong")
	}
	db := authPost(t, ts.URL+"/api/models/discover", sess, `{"platform":"groq"}`)
	for _, want := range []string{"gpt-4o", "text-embedding-3", "\"kind\":\"chat\"", "\"kind\":\"embedding\""} {
		if !strings.Contains(db, want) {
			t.Fatalf("discover missing %q: %s", want, db)
		}
	}
	rb := authPost(t, ts.URL+"/api/models/discovered", sess, `{"platform":"groq","models":[{"model":"gpt-4o","kind":"chat"}]}`)
	if !strings.Contains(rb, "\"added\":1") {
		t.Fatalf("register: %s", rb)
	}
	// model now exists as discovered -> test endpoint should attempt (no live chat upstream; expect ok:false, not 404)
	tb := authPost(t, ts.URL+"/api/models/"+firstID(t, ts.URL, sess)+"/test", sess, `{}`)
	if strings.Contains(tb, "model not found") {
		t.Fatalf("test: model row not found: %s", tb)
	}
}

func firstID(t *testing.T, base, sess string) string {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, base+"/api/admin/models", nil)
	req.Header.Set("Authorization", "Bearer "+sess)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b := readAll(resp.Body)
	// extract first "id":N
	i := strings.Index(b, "\"ID\":")
	if i < 0 {
		t.Fatalf("no id in %s", b)
	}
	b = b[i+4:]
	j := 0
	for j < len(b) && b[j] >= '0' && b[j] <= '9' {
		j++
	}
	return b[:j]
}

func TestKeyReveal(t *testing.T) {
	k := make([]byte, 32)
	st, _ := store.Open(t.TempDir()+"/rv.db", k)
	defer st.DB.Close()
	id, _ := st.AddKey("agnes", "k", "sk-supersecret-abc123", "")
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
	got := revealGet(t, ts.URL+"/api/keys/"+itoa(id)+"/reveal", lt.Token)
	if !strings.Contains(got, "sk-supersecret-abc123") {
		t.Fatalf("reveal body: %s", got)
	}
	// unauthenticated must not reveal
	resp, _ := http.Get(ts.URL + "/api/keys/" + itoa(id) + "/reveal")
	if resp.StatusCode == 200 {
		t.Fatal("reveal leaked without session")
	}
	resp.Body.Close()
}

func revealGet(t *testing.T, url, sess string) string {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, url, nil)
	req.Header.Set("Authorization", "Bearer "+sess)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	return readAll(resp.Body)
}
func itoa(n int64) string { return strings.TrimSpace(fmt.Sprintf("%d", n)) }

func TestKeysExportImport(t *testing.T) {
	k := make([]byte, 32)
	st, _ := store.Open(t.TempDir()+"/ei.db", k)
	defer st.DB.Close()
	st.AddKey("agnes", "k1", "sk-exported-secret-xyz", "")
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
	sess := lt.Token

	// export without reauth password -> 401
	req, _ := http.NewRequest("GET", ts.URL+"/api/keys/export", nil)
	req.Header.Set("Authorization", "Bearer "+sess)
	resp, _ := http.DefaultClient.Do(req)
	if resp.StatusCode != 401 {
		t.Fatalf("export no-reauth want 401 got %d", resp.StatusCode)
	}
	resp.Body.Close()

	// export with correct password -> contains plaintext
	req2, _ := http.NewRequest("GET", ts.URL+"/api/keys/export?format=json", nil)
	req2.Header.Set("Authorization", "Bearer "+sess)
	req2.Header.Set("x-reauth-password", "pw12345678")
	resp2, _ := http.DefaultClient.Do(req2)
	body := readAll(resp2.Body)
	resp2.Body.Close()
	if !strings.Contains(body, "sk-exported-secret-xyz") || !strings.Contains(body, "agnes") {
		t.Fatalf("export body: %s", body)
	}

	// import two keys
	imp := authPost(t, ts.URL+"/api/keys/import", sess, `{"keys":[{"platform":"groq","key":"gk-1","label":"a"},{"platform":"","key":"bad"}]}`)
	if !strings.Contains(imp, "\"imported\":1") || !strings.Contains(imp, "\"skipped\":1") {
		t.Fatalf("import: %s", imp)
	}
}
