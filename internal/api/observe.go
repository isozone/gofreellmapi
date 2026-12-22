package api

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// metrics is a dependency-free Prometheus exposition surface. The project ships
// with only sqlite + x/crypto, so instead of pulling in the Prometheus client we
// keep a small set of counters/gauges and render the text format by hand.
type metrics struct {
	reqTotal   atomic.Int64 // all requests
	errTotal   atomic.Int64 // 5xx responses
	inFlight   atomic.Int64
	durSumMs   atomic.Int64
	durCount   atomic.Int64

	mu        sync.Mutex
	byRoute   map[string]*routeCounts // key: "METHOD route status-class"
}

type routeCounts struct {
	n     int64
	durMs int64
}

func newMetrics() *metrics { return &metrics{byRoute: map[string]*routeCounts{}} }

func (m *metrics) record(method, route string, status int, d time.Duration) {
	m.reqTotal.Add(1)
	ms := d.Milliseconds()
	m.durSumMs.Add(ms)
	m.durCount.Add(1)
	if status >= 500 {
		m.errTotal.Add(1)
	}
	class := fmt.Sprintf("%dxx", status/100)
	key := method + " " + route + " " + class
	m.mu.Lock()
	rc := m.byRoute[key]
	if rc == nil {
		rc = &routeCounts{}
		m.byRoute[key] = rc
	}
	rc.n++
	rc.durMs += ms
	m.mu.Unlock()
}

// routeOf derives a low-cardinality route label. The concrete path is not used
// because it would blow up cardinality (ids, model names); we keep the matched
// pattern where Go's mux exposes it, otherwise the first two path segments.
func routeOf(r *http.Request) string {
	if p := r.Pattern; p != "" {
		// r.Pattern looks like "POST /v1/chat/completions".
		if i := strings.IndexByte(p, ' '); i >= 0 {
			return p[i+1:]
		}
		return p
	}
	segs := strings.Split(strings.TrimPrefix(r.URL.Path, "/"), "/")
	if len(segs) > 2 {
		segs = segs[:2]
	}
	return "/" + strings.Join(segs, "/")
}

const reqIDHeader = "X-Request-ID"

// requestID assigns (or forwards) a request id and echoes it on the response so
// a user-reported failure can be traced through the server log.
func requestID(r *http.Request) string {
	if v := r.Header.Get(reqIDHeader); v != "" && len(v) <= 128 {
		return v
	}
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// observe wraps the mux with request-id propagation and metric collection.
func (s *Server) observe(next http.Handler) http.Handler {
	if s.metrics == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		id := requestID(r)
		w.Header().Set(reqIDHeader, id)
		s.metrics.inFlight.Add(1)
		// Echo the id onto the request so downstream handlers and the log line
		// can correlate a failure report back to a single request.
		r.Header.Set(reqIDHeader, id)
		sr := &statusRecorder{ResponseWriter: w}
		defer func() {
			s.metrics.inFlight.Add(-1)
			code := sr.code
			if code == 0 {
				code = http.StatusOK
			}
			s.metrics.record(r.Method, routeOf(r), code, time.Since(start))
		}()
		next.ServeHTTP(sr, r)
	})
}

// metricsHandler renders the Prometheus text exposition format.
func (s *Server) metricsHandler(w http.ResponseWriter, r *http.Request) {
	m := s.metrics
	if m == nil {
		writeErr(w, http.StatusServiceUnavailable, "metrics disabled")
		return
	}
	var b strings.Builder
	line := func(k, v string) { b.WriteString(k); b.WriteByte(' '); b.WriteString(v); b.WriteByte('\n') }

	b.WriteString("# HELP gofreellmapi_requests_total Total HTTP requests served.\n")
	b.WriteString("# TYPE gofreellmapi_requests_total counter\n")
	line("gofreellmapi_requests_total", strconv.FormatInt(m.reqTotal.Load(), 10))

	b.WriteString("# HELP gofreellmapi_errors_total Responses with status >= 500.\n")
	b.WriteString("# TYPE gofreellmapi_errors_total counter\n")
	line("gofreellmapi_errors_total", strconv.FormatInt(m.errTotal.Load(), 10))

	b.WriteString("# HELP gofreellmapi_requests_in_flight Requests currently being served.\n")
	b.WriteString("# TYPE gofreellmapi_requests_in_flight gauge\n")
	line("gofreellmapi_requests_in_flight", strconv.FormatInt(m.inFlight.Load(), 10))

	b.WriteString("# HELP gofreellmapi_request_duration_ms_sum Cumulative request time in ms.\n")
	b.WriteString("# TYPE gofreellmapi_request_duration_ms_sum counter\n")
	line("gofreellmapi_request_duration_ms_sum", strconv.FormatInt(m.durSumMs.Load(), 10))

	b.WriteString("# HELP gofreellmapi_uptime_seconds Process uptime.\n")
	b.WriteString("# TYPE gofreellmapi_uptime_seconds counter\n")
	line("gofreellmapi_uptime_seconds", strconv.FormatInt(int64(time.Since(processStart).Seconds()), 10))

	m.mu.Lock()
	keys := make([]string, 0, len(m.byRoute))
	for k := range m.byRoute {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	b.WriteString("# HELP gofreellmapi_route_requests_total Requests per route and status class.\n")
	b.WriteString("# TYPE gofreellmapi_route_requests_total counter\n")
	for _, k := range keys {
		parts := strings.SplitN(k, " ", 3)
		if len(parts) != 3 {
			continue
		}
		rc := m.byRoute[k]
		b.WriteString("gofreellmapi_route_requests_total{method=\"" + parts[0] + "\",route=\"" + parts[1] + "\",status=\"" + parts[2] + "\"} ")
		b.WriteString(strconv.FormatInt(rc.n, 10))
		b.WriteByte('\n')
	}
	m.mu.Unlock()

	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(b.String()))
}

var processStart = time.Now()
