package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestObserveSetsRequestIDAndRecords(t *testing.T) {
	s := &Server{metrics: newMetrics()}
	h := s.observe(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("X-Request-ID"); got == "" {
			t.Error("request should carry a generated X-Request-ID")
		}
		w.WriteHeader(http.StatusOK)
	}))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/v1/chat/completions", nil)
	h.ServeHTTP(rec, req)

	if rec.Header().Get("X-Request-ID") == "" {
		t.Error("response must echo X-Request-ID")
	}
	if s.metrics.reqTotal.Load() == 0 {
		t.Error("request counter must increment")
	}
}

func TestObserveForwardsClientRequestID(t *testing.T) {
	s := &Server{metrics: newMetrics()}
	var seen string
	h := s.observe(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.Header.Get("X-Request-ID")
	}))
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/healthz", nil)
	req.Header.Set("X-Request-ID", "trace-abc")
	h.ServeHTTP(rec, req)
	if seen != "trace-abc" {
		t.Fatalf("client request id not forwarded, got %q", seen)
	}
}

func TestMetricsHandlerRendersPrometheus(t *testing.T) {
	s := &Server{metrics: newMetrics()}
	// Seed one request.
	inner := s.observe(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeErr(w, http.StatusBadRequest, "boom")
	}))
	rec := httptest.NewRecorder()
	inner.ServeHTTP(rec, httptest.NewRequest("POST", "/v1/chat/completions", nil))

	srv := httptest.NewServer(http.HandlerFunc(s.metricsHandler))
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var bbuf strings.Builder
	if _, err := io.Copy(&bbuf, resp.Body); err != nil {
		t.Fatal(err)
	}
	body := bbuf.String()
	for _, want := range []string{
		"gofreellmapi_requests_total 1",
		"gofreellmapi_route_requests_total{method=\"POST\",route=\"/v1/chat\",status=\"4xx\"} 1",
	} {
		_ = resp
		if !strings.Contains(body, want) {
			t.Errorf("metrics body missing %q\n--- body ---\n%s", want, body)
		}
	}
}

