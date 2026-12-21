package provider

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// OpenAICompat is a generic adapter for any OpenAI-compatible gateway
// (Agnes, custom endpoints, most free-tier relays). One shared, pooled
// http.Transport serves every instance -> bounded FDs and connection reuse,
// which is what carries high concurrency.
type OpenAICompat struct {
	platform string
	modelID  string
	baseURL  string
	apiKey   string
	keyID    int64
	timeout  time.Duration
	client   *http.Client
}

func NewOpenAICompat(platform, modelID, baseURL, apiKey string, timeout time.Duration, maxIdle int) *OpenAICompat {
	tr := &http.Transport{
		MaxIdleConns:        maxIdle,
		MaxIdleConnsPerHost: maxIdle,
		IdleConnTimeout:     90 * time.Second,
		DialContext:         (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12},
		ForceAttemptHTTP2:   true,
	}
	return &OpenAICompat{
		platform: platform, modelID: modelID, baseURL: strings.TrimRight(baseURL, "/"),
		apiKey: apiKey, timeout: timeout,
		client: &http.Client{Transport: tr}, // no client.Timeout: streaming is bounded by ctx
	}
}

func (p *OpenAICompat) Platform() string { return p.platform }
func (p *OpenAICompat) ModelID() string  { return p.modelID }
func (p *OpenAICompat) KeyID() int64     { return p.keyID }

// WithKeyID tags the provider with its source api_keys row for cap enforcement.
func (p *OpenAICompat) WithKeyID(id int64) *OpenAICompat { p.keyID = id; return p }

// WithProxy routes this provider's egress through an HTTP/SOCKS proxy URL.
func (p *OpenAICompat) WithProxy(proxyURL string) *OpenAICompat {
	if proxyURL == "" {
		return p
	}
	if u, err := url.Parse(proxyURL); err == nil {
		if tr, ok := p.client.Transport.(*http.Transport); ok {
			tr.Proxy = http.ProxyURL(u)
		}
	}
	return p
}

func (p *OpenAICompat) do(req *ChatRequest) (*http.Request, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	r, err := http.NewRequest(http.MethodPost, p.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	r.Header.Set("Content-Type", "application/json")
	if p.apiKey != "" {
		r.Header.Set("Authorization", "Bearer "+p.apiKey)
	}
	return r, nil
}

func (p *OpenAICompat) Chat(ctx context.Context, req *ChatRequest) (*ChatResponse, error) {
	cctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()
	r, err := p.do(req)
	if err != nil {
		return nil, err
	}
	resp, err := p.client.Do(r.WithContext(cctx))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s chat upstream %d: %s", p.platform, resp.StatusCode, snippet(raw))
	}
	var out ChatResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("%s chat decode: %w", p.platform, err)
	}
	return &out, nil
}

func (p *OpenAICompat) Stream(ctx context.Context, req *ChatRequest, onChunk func(string) error) error {
	cctx, cancel := context.WithCancel(ctx)
	defer cancel()
	sreq := *req
	sreq.Stream = true
	r, err := p.do(&sreq)
	if err != nil {
		return err
	}
	resp, err := p.client.Do(r.WithContext(cctx))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return fmt.Errorf("%s stream upstream %d: %s", p.platform, resp.StatusCode, snippet(raw))
	}
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r")
		if line == "" || !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			return nil
		}
		if err := onChunk(data); err != nil {
			return err
		}
	}
	return sc.Err()
}

func snippet(b []byte) string {
	s := string(b)
	if len(s) > 200 {
		return s[:200]
	}
	return s
}
