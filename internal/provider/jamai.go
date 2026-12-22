package provider

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"time"
)

// Jamai is a standalone OpenAI-compatible gateway that requires an extra
// X-PROJECT-ID header alongside the Bearer PAT. The stored credential has
// the form "proj_xxx:jamai_pat_xxx" (exported by the Node UI as a single
// string). Base URL: https://api.jamaibase.com/api/v1.
type Jamai struct {
	platform  string
	modelID   string
	projectID string
	keyID     int64
	apiKey    string // PAT
	timeout   time.Duration
	client    *http.Client
	base      string
}

var jamaiCredRe = regexp.MustCompile(`^(proj_[A-Za-z0-9_-]+):(jamai_pat_[A-Za-z0-9_-]+)$`)

// NewJamai parses a "proj_xxx:jamai_pat_xxx" credential. Returns an error
// when the format is invalid.
func NewJamai(platform, modelID, credential string, timeout time.Duration) (*Jamai, error) {
	m := jamaiCredRe.FindStringSubmatch(credential)
	if m == nil {
		return nil, fmt.Errorf("jamai: credential must be proj_xxx:jamai_pat_xxx")
	}
	tr := &http.Transport{
		MaxIdleConns:        128,
		MaxIdleConnsPerHost: 128,
		IdleConnTimeout:     90 * time.Second,
		DialContext:         (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12},
		ForceAttemptHTTP2:   true,
	}
	return &Jamai{
		platform:  platform,
		modelID:   modelID,
		projectID: m[1],
		apiKey:    m[2],
		timeout:   timeout,
		client:    &http.Client{Transport: tr},
		base:      jamaiBaseURL,
	}, nil
}

const jamaiBaseURL = "https://api.jamaibase.com/api/v1"

// WithTestBase overrides the upstream base URL (used by tests).
func (j *Jamai) WithTestBase(u string) *Jamai { j.base = u; return j }

func (j *Jamai) Platform() string          { return j.platform }
func (j *Jamai) ModelID() string           { return j.modelID }
func (j *Jamai) KeyID() int64              { return j.keyID }
func (j *Jamai) WithKeyID(id int64) *Jamai { j.keyID = id; return j }

func (j *Jamai) headers() map[string]string {
	return map[string]string{
		"Authorization": "Bearer " + j.apiKey,
		"X-PROJECT-ID":  j.projectID,
		"Content-Type":  "application/json",
	}
}

func (j *Jamai) do(req *ChatRequest, stream bool) (*http.Request, error) {
	sr := *req
	sr.Stream = stream
	body, err := json.Marshal(sr)
	if err != nil {
		return nil, err
	}
	r, err := http.NewRequest(http.MethodPost, j.base+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	for k, v := range j.headers() {
		r.Header.Set(k, v)
	}
	return r, nil
}

func (j *Jamai) Chat(ctx context.Context, req *ChatRequest) (*ChatResponse, error) {
	cctx, cancel := context.WithTimeout(ctx, j.timeout)
	defer cancel()
	r, err := j.do(req, false)
	if err != nil {
		return nil, err
	}
	resp, err := j.client.Do(r.WithContext(cctx))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("jamai chat upstream %d: %s", resp.StatusCode, snippet(raw))
	}
	var out ChatResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("jamai chat decode: %w", err)
	}
	return &out, nil
}

func (j *Jamai) Stream(ctx context.Context, req *ChatRequest, onChunk func(string) error) error {
	r, err := j.do(req, true)
	if err != nil {
		return err
	}
	resp, err := j.client.Do(r.WithContext(ctx))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return fmt.Errorf("jamai stream upstream %d: %s", resp.StatusCode, snippet(raw))
	}
	return sseScan(resp.Body, onChunk)
}

// WithProxy routes egress through a proxy URL (mirrors OpenAICompat).
func (j *Jamai) WithProxy(proxyURL string) *Jamai {
	if proxyURL == "" {
		return j
	}
	if u, err := url.Parse(proxyURL); err == nil {
		if tr, ok := j.client.Transport.(*http.Transport); ok {
			tr.Proxy = http.ProxyURL(u)
		}
	}
	return j
}
