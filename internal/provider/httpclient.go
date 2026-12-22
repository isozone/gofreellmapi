package provider

import (
	"crypto/tls"
	"net"
	"net/http"
	"time"
)

// sharedTransport is one pooled http.Transport shared by every adapter that
// allocates a per-instance client. Bounded idle conns keep FD usage flat
// under high concurrency (mirrors OpenAICompat).
var sharedTransport = &http.Transport{
	MaxIdleConns:        128,
	MaxIdleConnsPerHost: 128,
	IdleConnTimeout:     90 * time.Second,
	DialContext:         (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
	TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12},
	ForceAttemptHTTP2:   true,
}

// newAdapterClient builds a *http.Client backed by sharedTransport with an
// overall request Timeout. Streaming calls bound themselves with context
// instead; the Timeout still caps non-streaming requests.
func newAdapterClient(timeout time.Duration) *http.Client {
	return &http.Client{Transport: sharedTransport, Timeout: timeout}
}
