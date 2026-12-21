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

// mockUpstream serves OpenAI/Agnes-compatible media endpoints.
func mockUpstream() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/embeddings"):
			io.WriteString(w, `{"object":"list","model":"embed-1","data":[{"object":"embedding","index":0,"embedding":[0.1,0.2,0.3]}]}`)
		case strings.HasSuffix(r.URL.Path, "/images/generations"):
			io.WriteString(w, `{"created":1,"data":[{"url":"https://img/x.png"}]}`)
		case r.URL.Path == "/v1/videos" && r.Method == http.MethodPost:
			io.WriteString(w, `{"id":"up-123","status":"queued"}`)
		case strings.HasPrefix(r.URL.Path, "/v1/videos/"):
			io.WriteString(w, `{"id":"up-123","status":"completed","metadata":{"url":"https://vid/out.mp4"}}`)
		default:
			w.WriteHeader(404)
		}
	}))
}

func newMediaServer(t *testing.T) (*httptest.Server, *store.Store, string) {
	t.Helper()
	k, _ := hex.DecodeString("0300000000000000000000000000000000000000000000000000000000000003")
	st, err := store.Open(t.TempDir()+"/m.db", k)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.DB.Close() })
	up := mockUpstream()
	t.Cleanup(up.Close)
	base := up.URL + "/v1"
	reg := provider.NewRegistry()
	// The same adapter implements chat + media; register per model id.
	for _, mid := range []string{"embed-1", "flux", "agnes-video-2.5-flash"} {
		reg.Add(provider.NewOpenAICompat("test", mid, base, "key", 10*time.Second, 16))
	}
	tok, _ := st.EnsureUnifiedToken()
	srv := New(reg, router.New(reg, 5*time.Second, 10*time.Second), st, auth.NewSessions(time.Hour), tok)
	ts := httptest.NewServer(srv.Handlers())
	t.Cleanup(ts.Close)
	return ts, st, tok
}

func authGet(t *testing.T, method, url, tok, body string) (int, []byte) {
	t.Helper()
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	req, _ := http.NewRequest(method, url, rd)
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, b
}

func TestMediaEndpoints(t *testing.T) {
	ts, st, tok := newMediaServer(t)

	// embeddings
	code, body := authGet(t, "POST", ts.URL+"/v1/embeddings", tok, `{"model":"embed-1","input":"hello"}`)
	if code != 200 {
		t.Fatalf("embeddings = %d: %s", code, body)
	}
	var er provider.EmbeddingsResponse
	if json.Unmarshal(body, &er) != nil || len(er.Data) != 1 || len(er.Data[0].Embedding) != 3 {
		t.Fatalf("bad embeddings body: %s", body)
	}

	// images
	code, body = authGet(t, "POST", ts.URL+"/v1/images/generations", tok, `{"model":"flux","prompt":"cat","n":1,"size":"1024x1024"}`)
	if code != 200 {
		t.Fatalf("images = %d: %s", code, body)
	}
	var ir provider.ImageResponse
	json.Unmarshal(body, &ir)
	if len(ir.Data) != 1 || !strings.Contains(ir.Data[0].URL, "x.png") {
		t.Fatalf("bad image body: %s", body)
	}

	// video create
	code, body = authGet(t, "POST", ts.URL+"/v1/videos", tok, `{"model":"agnes-video-2.5-flash","prompt":"waves","mode":"text","seconds":4,"size":"720P"}`)
	if code != 200 {
		t.Fatalf("video create = %d: %s", code, body)
	}
	var vc struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	json.Unmarshal(body, &vc)
	if vc.ID == "" {
		t.Fatalf("no job id: %s", body)
	}
	// video poll -> completed with url
	code, body = authGet(t, "GET", ts.URL+"/v1/videos/"+vc.ID, tok, "")
	if code != 200 {
		t.Fatalf("video poll = %d: %s", code, body)
	}
	var vg struct {
		Status string `json:"status"`
		URL    string `json:"url"`
	}
	json.Unmarshal(body, &vg)
	if vg.Status != "completed" || !strings.Contains(vg.URL, "out.mp4") {
		t.Fatalf("video not completed: %s", body)
	}
	// the poll must have persisted the terminal state
	row, ok, _ := st.GetVideoJob(vc.ID)
	if !ok || row.Status != "completed" || !strings.Contains(row.ResultURL, "out.mp4") {
		t.Fatalf("job not persisted completed: %+v", row)
	}
}

// no-auth guard
func TestMediaRequiresToken(t *testing.T) {
	ts, _, _ := newMediaServer(t)
	resp, err := http.Post(ts.URL+"/v1/embeddings", "application/json", strings.NewReader(`{"input":"x"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Fatalf("no-token embeddings = %d, want 401", resp.StatusCode)
	}
}
