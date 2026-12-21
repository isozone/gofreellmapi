package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"gofreellmapi/internal/auth"
)

func sessDo(t *testing.T, method, url, sess, body string) (int, []byte) {
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	req, _ := http.NewRequest(method, url, rd)
	if sess != "" {
		req.Header.Set("Authorization", "Bearer "+sess)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, b
}

func TestBackupAndConfig(t *testing.T) {
	ts, st, _ := newMediaServer(t)
	const pw = "pwxyz12345"
	hash, _ := auth.HashPassword(pw)
	if _, err := st.AddUser("a@b.c", hash); err != nil {
		t.Fatal(err)
	}
	lbody := `{"email":"a@b.c","password":"` + pw + `"}`
	code, b := sessDo(t, "POST", ts.URL+"/api/login", "", lbody)
	if code != 200 {
		t.Fatalf("login %d %s", code, b)
	}
	var lr struct{ Token string }
	json.Unmarshal(b, &lr)
	sess := lr.Token

	// config apply (providers + models)
	code, b = sessDo(t, "POST", ts.URL+"/api/config", sess, `{"providers":[{"platform":"groq","base_url":"https://api.groq.com/openai/v1"}],"models":[{"platform":"groq","model_id":"llama-3.1-8b"}]}`)
	if code != 200 || !strings.Contains(string(b), `"providers":1`) {
		t.Fatalf("config %d %s", code, b)
	}
	_, mb := sessDo(t, "GET", ts.URL+"/api/admin/models", sess, "")
	if !strings.Contains(string(mb), "llama-3.1-8b") {
		t.Fatalf("model not present: %s", mb)
	}
	// idempotent admin (same email) → admin:0 (already exists)
	_, ab := sessDo(t, "POST", ts.URL+"/api/config", sess, `{"admin":{"email":"a@b.c","password":"***"}}`)
	if !strings.Contains(string(ab), `"admin":0`) {
		t.Fatalf("admin not idempotent: %s", ab)
	}
	// backups
	code, bb := sessDo(t, "POST", ts.URL+"/api/backups", sess, "")
	if code != 201 {
		t.Fatalf("backup create %d %s", code, bb)
	}
	var bi struct{ Name string }
	json.Unmarshal(bb, &bi)
	_, lb := sessDo(t, "GET", ts.URL+"/api/backups", sess, "")
	if !strings.Contains(string(lb), bi.Name) {
		t.Fatalf("backup not listed: %s", lb)
	}
	if code, _ = sessDo(t, "DELETE", ts.URL+"/api/backups/"+bi.Name, sess, ""); code != 200 {
		t.Fatalf("backup delete code %d", code)
	}
}
