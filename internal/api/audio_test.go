package api

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"io"
	"mime/multipart"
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

func audioUpstream() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/audio/speech"):
			w.Header().Set("Content-Type", "audio/mpeg")
			w.Write([]byte("FAKEAUDIO"))
		case strings.HasSuffix(r.URL.Path, "/audio/transcriptions"):
			_, _ = io.ReadAll(r.Body)
			w.Write([]byte(`{"text":"hello transcript"}`))
		default:
			w.WriteHeader(404)
		}
	}))
}

func newAudioServer(t *testing.T) (*httptest.Server, string) {
	k, _ := hex.DecodeString("0500000000000000000000000000000000000000000000000000000000000005")
	st, _ := store.Open(t.TempDir()+"/au.db", k)
	t.Cleanup(func() { st.DB.Close() })
	up := audioUpstream()
	t.Cleanup(up.Close)
	reg := provider.NewRegistry()
	for _, mid := range []string{"tts-1", "whisper-1"} {
		reg.Add(provider.NewOpenAICompat("test", mid, up.URL+"/v1", "key", 10*time.Second, 16))
	}
	tok, _ := st.EnsureUnifiedToken()
	srv := New(reg, router.New(reg, 5*time.Second, 10*time.Second), st, auth.NewSessions(time.Hour), tok)
	ts := httptest.NewServer(srv.Handlers())
	t.Cleanup(ts.Close)
	return ts, tok
}

func TestAudio(t *testing.T) {
	ts, tok := newAudioServer(t)
	// TTS
	req, _ := http.NewRequest("POST", ts.URL+"/v1/audio/speech", strings.NewReader(`{"model":"tts-1","voice":"alloy","input":"hi"}`))
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, _ := http.DefaultClient.Do(req)
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || string(body) != "FAKEAUDIO" || !strings.Contains(resp.Header.Get("Content-Type"), "audio") {
		t.Fatalf("tts = %d ct=%q body=%q", resp.StatusCode, resp.Header.Get("Content-Type"), body)
	}
	// STT multipart
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "a.wav")
	fw.Write([]byte("WAVDATA"))
	_ = mw.WriteField("model", "whisper-1")
	mw.Close()
	req, _ = http.NewRequest("POST", ts.URL+"/v1/audio/transcriptions", &buf)
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, _ = http.DefaultClient.Do(req)
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	var tr struct{ Text string }
	json.Unmarshal(body, &tr)
	if resp.StatusCode != 200 || tr.Text != "hello transcript" {
		t.Fatalf("stt = %d body=%s", resp.StatusCode, body)
	}
	// no-auth
	resp, _ = http.Post(ts.URL+"/v1/audio/speech", "application/json", strings.NewReader(`{}`))
	if resp != nil {
		resp.Body.Close()
		if resp.StatusCode != 401 {
			t.Fatalf("no-auth tts = %d", resp.StatusCode)
		}
	}
}
