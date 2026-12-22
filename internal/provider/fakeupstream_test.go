package provider

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// fakeUpstream wraps an httptest.Server and records the last request for
// assertions. Adapters point at f.URL via their WithTestBase method.
type fakeUpstream struct {
	*httptest.Server
	lastPath   string
	lastQuery  string
	lastHeader http.Header
	lastBody   []byte
}

func newFakeUpstream(t *testing.T, handler http.HandlerFunc) *fakeUpstream {
	f := &fakeUpstream{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.lastPath = r.URL.Path
		f.lastQuery = r.URL.RawQuery
		f.lastHeader = r.Header.Clone()
		if r.Body != nil {
			if b, err := io.ReadAll(r.Body); err == nil {
				f.lastBody = b
			}
		}
		handler(w, r)
	}))
	return f
}

// bodyJSON unmarshals the captured request body into a map.
func (f *fakeUpstream) bodyJSON(t *testing.T) map[string]any {
	var m map[string]any
	if err := json.Unmarshal(f.lastBody, &m); err != nil {
		t.Fatalf("bad request JSON: %v (body=%s)", err, f.lastBody)
	}
	return m
}

// writeJSONResponse writes a JSON response with the given status code.
func writeJSONResponse(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
