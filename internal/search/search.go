// Package search implements web-search providers (POST /v1/search) and the
// per-platform wire adapters. Engines live in media_models (modality=search) and
// authenticate with api_keys for their platform, matching the Node model:
// search providers never serve chat, only /v1/search / agent web_search tools.
package search

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Hit is one normalized search result.
type Hit struct {
	Title   string   `json:"title"`
	URL     string   `json:"url"`
	Content string   `json:"content"`
	Score   *float64 `json:"score,omitempty"`
}

// Response is the /v1/search payload.
type Response struct {
	Query   string `json:"query"`
	Engine  string `json:"engine"`
	Results []Hit  `json:"results"`
}

// Engine describes a configured search backend to call.
type Engine struct {
	Platform string
	Key      string // decrypted api key; a sentinel/"" means anonymous/keyless
}

var parallelMCPURL = "https://search.parallel.ai/mcp"

// isAnon reports whether a stored credential is llmfree's anonymous sentinel
// (these providers work keyless over a public/MCP endpoint).
func isAnon(k string) bool {
	switch k {
	case "", "no-key", "anonymous", "0000000000":
		return true
	}
	return false
}

var (
	// Endpoint base URLs (vars so tests / reconfig can override).
	parallelBase = "https://api.parallel.ai/v1"
	keenableBase = "https://api.keenable.ai/v1"
)

type client struct{ hc *http.Client }

// NewClient returns a searcher client.
func NewClient() *Client { return &Client{&client{hc: &http.Client{Timeout: 30 * time.Second}}} }

var (
	tavilyBase     = "https://api.tavily.com"
	braveBase      = "https://api.search.brave.com/res/v1"
	exaBase        = "https://api.exa.ai"
	firecrawlBase  = "https://api.firecrawl.dev/v2"
	linkupBase     = "https://api.linkup.so/v1"
	serpsearchBase = "https://api.serpsearch.com/api/v1"
	outcrawlBase   = "https://api.outcrawl.ai/v1"
	tinyfishSearch = "https://api.search.tinyfish.ai/"
)

// Client runs searches across engines.
type Client struct{ c *client }

// Run executes query against a single engine platform, trying each in priority
// order until one succeeds. Returns the first non-error result.
func (cl *Client) Run(ctx context.Context, query string, maxResults int, engines []Engine) (*Response, error) {
	if maxResults <= 0 {
		maxResults = 5
	}
	var lastErr error
	for _, e := range engines {
		var hits []Hit
		var err error
		switch e.Platform {
		case "parallel":
			hits, err = cl.parallel(ctx, e, query, maxResults)
		case "keenable":
			hits, err = cl.keenable(ctx, e, query, maxResults)
		case "tavily":
			hits, err = cl.tavily(ctx, e, query, maxResults)
		case "brave":
			hits, err = cl.brave(ctx, e, query, maxResults)
		case "exa":
			hits, err = cl.exa(ctx, e, query, maxResults)
		case "firecrawl":
			hits, err = cl.firecrawl(ctx, e, query, maxResults)
		case "linkup":
			hits, err = cl.linkup(ctx, e, query, maxResults)
		case "serpsearch":
			hits, err = cl.serpsearch(ctx, e, query, maxResults)
		case "outcrawl":
			hits, err = cl.outcrawl(ctx, e, query, maxResults)
		case "tinyfish":
			hits, err = cl.tinyfish(ctx, e, query, maxResults)
		default:
			err = fmt.Errorf("no search adapter for platform %q", e.Platform)
		}
		if err != nil {
			lastErr = err
			continue
		}
		return &Response{Query: query, Engine: e.Platform, Results: hits}, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no search engines configured")
	}
	return nil, lastErr
}

func (cl *Client) postJSON(ctx context.Context, url string, headers map[string]string, body any) ([]byte, error) {
	b, _ := json.Marshal(body)
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	req = req.WithContext(ctx)
	resp, err := cl.c.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("upstream %d: %s", resp.StatusCode, snip(raw))
	}
	return raw, nil
}

// parallel: anonymous callers go over the MCP server (tools/call web_search, no
// account); a real key uses the REST /search endpoint with x-api-key.
func (cl *Client) parallel(ctx context.Context, e Engine, query string, n int) ([]Hit, error) {
	if isAnon(e.Key) {
		return cl.parallelMCP(ctx, query, n)
	}
	body := map[string]any{
		"objective":         query,
		"search_queries":    []string{query},
		"mode":              "fast",
		"advanced_settings": map[string]any{"max_results": n},
	}
	raw, err := cl.postJSON(ctx, parallelBase+"/search", map[string]string{"x-api-key": strings.TrimSpace(e.Key)}, body)
	if err != nil {
		return nil, err
	}
	var parsed struct {
		Results []struct {
			Title    string   `json:"title"`
			URL      string   `json:"url"`
			Excerpts []string `json:"excerpts"`
		} `json:"results"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("parallel decode: %w", err)
	}
	hits := make([]Hit, 0, len(parsed.Results))
	for _, r := range parsed.Results {
		if len(hits) >= n {
			break
		}
		title := r.Title
		if title == "" {
			title = r.URL
		}
		hits = append(hits, Hit{Title: title, URL: r.URL, Content: strings.Join(r.Excerpts, " … ")})
	}
	return hits, nil
}

// keenable: POST https://api.keenable.ai/v1/search (or /search/public when
// anonymous), header X-Keenable-Title + X-API-Key (keyed only).
func (cl *Client) keenable(ctx context.Context, e Engine, query string, n int) ([]Hit, error) {
	anon := isAnon(e.Key)
	url := keenableBase + "/search"
	if anon {
		url += "/public"
	}
	headers := map[string]string{"X-Keenable-Title": "gofreellmapi"}
	if !anon {
		headers["X-API-Key"] = strings.TrimSpace(e.Key)
	}
	raw, err := cl.postJSON(ctx, url, headers, map[string]any{"query": query, "max_results": n})
	if err != nil {
		return nil, err
	}
	var parsed struct {
		Results []struct {
			Title       string  `json:"title"`
			URL         string  `json:"url"`
			Snippet     string  `json:"snippet"`
			Description string  `json:"description"`
			Score       float64 `json:"score"`
		} `json:"results"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("keenable decode: %w", err)
	}
	hits := make([]Hit, 0, len(parsed.Results))
	for _, r := range parsed.Results {
		if len(hits) >= n {
			break
		}
		title := r.Title
		if title == "" {
			title = r.URL
		}
		content := r.Snippet
		if content == "" {
			content = r.Description
		}
		var sc *float64
		if r.Score != 0 {
			v := r.Score
			sc = &v
		}
		hits = append(hits, Hit{Title: title, URL: r.URL, Content: content, Score: sc})
	}
	return hits, nil
}

// parallelMCP runs an anonymous web_search over the Parallel MCP server.
func (cl *Client) parallelMCP(ctx context.Context, query string, n int) ([]Hit, error) {
	rpc := map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": "web_search", "arguments": map[string]any{
			"objective": query, "search_queries": []string{query}, "max_results": n,
		}},
	}
	b, _ := json.Marshal(rpc)
	req, err := http.NewRequest(http.MethodPost, parallelMCPURL, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req = req.WithContext(ctx)
	resp, err := cl.c.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("parallel mcp %d: %s", resp.StatusCode, snip(raw))
	}
	payload := raw
	if strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream") {
		// take the last data: event
		for _, line := range strings.Split(string(raw), "\n") {
			if strings.HasPrefix(line, "data:") {
				payload = []byte(strings.TrimSpace(strings.TrimPrefix(line, "data:")))
			}
		}
	}
	var rpcResp struct {
		Result struct {
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
			IsError bool `json:"isError"`
		} `json:"result"`
	}
	if err := json.Unmarshal(payload, &rpcResp); err != nil {
		return nil, fmt.Errorf("parallel mcp decode: %w", err)
	}
	if rpcResp.Result.IsError {
		return nil, fmt.Errorf("parallel mcp tool error")
	}
	for _, c := range rpcResp.Result.Content {
		if c.Type != "text" || c.Text == "" {
			continue
		}
		var inner struct {
			Results []struct {
				Title    string   `json:"title"`
				URL      string   `json:"url"`
				Excerpts []string `json:"excerpts"`
			} `json:"results"`
		}
		if json.Unmarshal([]byte(c.Text), &inner) != nil {
			continue
		}
		hits := make([]Hit, 0, len(inner.Results))
		for _, r := range inner.Results {
			if len(hits) >= n {
				break
			}
			title := r.Title
			if title == "" {
				title = r.URL
			}
			hits = append(hits, Hit{Title: title, URL: r.URL, Content: strings.Join(r.Excerpts, " … ")})
		}
		if len(hits) > 0 {
			return hits, nil
		}
	}
	return nil, fmt.Errorf("parallel mcp returned no results")
}

func (cl *Client) getJSON(ctx context.Context, url string, headers map[string]string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	req = req.WithContext(ctx)
	resp, err := cl.c.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("upstream %d: %s", resp.StatusCode, snip(raw))
	}
	return raw, nil
}

// tavily: POST /search Bearer {query,max_results} -> results[{title,url,content,score}]
func (cl *Client) tavily(ctx context.Context, e Engine, q string, n int) ([]Hit, error) {
	raw, err := cl.postJSON(ctx, tavilyBase+"/search", map[string]string{"Authorization": "Bearer " + e.Key},
		map[string]any{"query": q, "max_results": n})
	if err != nil {
		return nil, err
	}
	var p struct {
		Results []struct {
			Title   string  `json:"title"`
			URL     string  `json:"url"`
			Content string  `json:"content"`
			Score   float64 `json:"score"`
		} `json:"results"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	hits := make([]Hit, 0, len(p.Results))
	for _, r := range p.Results {
		if len(hits) >= n {
			break
		}
		hits = append(hits, Hit{Title: r.Title, URL: r.URL, Content: r.Content})
	}
	return hits, nil
}

// brave: GET /web/search?q&count&text_decorations=false header X-Subscription-Token -> web.results
func (cl *Client) brave(ctx context.Context, e Engine, q string, n int) ([]Hit, error) {
	u := fmt.Sprintf("%s/web/search?q=%s&count=%d&text_decorations=false", braveBase, url.QueryEscape(q), n)
	raw, err := cl.getJSON(ctx, u, map[string]string{"X-Subscription-Token": e.Key, "Accept": "application/json"})
	if err != nil {
		return nil, err
	}
	var p struct {
		Web struct {
			Results []struct {
				Title       string `json:"title"`
				URL         string `json:"url"`
				Description string `json:"description"`
			} `json:"results"`
		} `json:"web"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	hits := make([]Hit, 0, len(p.Web.Results))
	for _, r := range p.Web.Results {
		if len(hits) >= n {
			break
		}
		hits = append(hits, Hit{Title: r.Title, URL: r.URL, Content: r.Description})
	}
	return hits, nil
}

// exa: POST /search x-api-key {query,numResults,type:auto} -> results[{title,url,text/summary/highlights}]
func (cl *Client) exa(ctx context.Context, e Engine, q string, n int) ([]Hit, error) {
	raw, err := cl.postJSON(ctx, exaBase+"/search", map[string]string{"x-api-key": e.Key},
		map[string]any{"query": q, "numResults": n, "type": "auto", "contents": map[string]any{"text": map[string]any{"maxCharacters": 1500}}})
	if err != nil {
		return nil, err
	}
	var p struct {
		Results []struct {
			Title      string   `json:"title"`
			URL        string   `json:"url"`
			Text       string   `json:"text"`
			Summary    string   `json:"summary"`
			Highlights []string `json:"highlights"`
		} `json:"results"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	hits := make([]Hit, 0, len(p.Results))
	for _, r := range p.Results {
		if len(hits) >= n {
			break
		}
		content := r.Text
		if content == "" {
			content = r.Summary
		}
		if content == "" {
			content = strings.Join(r.Highlights, " … ")
		}
		hits = append(hits, Hit{Title: r.Title, URL: r.URL, Content: content})
	}
	return hits, nil
}

// firecrawl: POST /search Bearer {query,limit,sources:[web]} -> data.web[]|data[]
func (cl *Client) firecrawl(ctx context.Context, e Engine, q string, n int) ([]Hit, error) {
	raw, err := cl.postJSON(ctx, firecrawlBase+"/search", map[string]string{"Authorization": "Bearer " + e.Key},
		map[string]any{"query": q, "limit": n, "sources": []string{"web"}})
	if err != nil {
		return nil, err
	}
	var p struct {
		Data json.RawMessage `json:"data"`
	}
	json.Unmarshal(raw, &p)
	// data may be a flat array or an object with web/news
	var rows []map[string]any
	var flat []map[string]any
	if json.Unmarshal(p.Data, &flat) == nil {
		rows = flat
	} else {
		var grouped struct {
			Web []map[string]any `json:"web"`
		}
		if json.Unmarshal(p.Data, &grouped) == nil {
			rows = grouped.Web
		}
	}
	hits := make([]Hit, 0, len(rows))
	for _, r := range rows {
		if len(hits) >= n {
			break
		}
		hits = append(hits, Hit{Title: asString(r["title"]), URL: asString(r["url"]), Content: firstNonEmptyStr(asString(r["description"]), asString(r["snippet"]), asString(r["markdown"]))})
	}
	return hits, nil
}

// linkup: POST /search Bearer {q,depth:standard,outputType:searchResults,maxResults} -> results[{name,url,content}]
func (cl *Client) linkup(ctx context.Context, e Engine, q string, n int) ([]Hit, error) {
	raw, err := cl.postJSON(ctx, linkupBase+"/search", map[string]string{"Authorization": "Bearer " + e.Key},
		map[string]any{"q": q, "depth": "standard", "outputType": "searchResults", "maxResults": n})
	if err != nil {
		return nil, err
	}
	var p struct {
		Results []struct {
			Name    string `json:"name"`
			URL     string `json:"url"`
			Content string `json:"content"`
			Type    string `json:"type"`
		} `json:"results"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	hits := make([]Hit, 0, len(p.Results))
	for _, r := range p.Results {
		if len(hits) >= n {
			break
		}
		if r.Type != "" && r.Type != "text" {
			continue
		}
		hits = append(hits, Hit{Title: r.Name, URL: r.URL, Content: r.Content})
	}
	return hits, nil
}

// serpsearch: GET /search?query Authorization Bearer -> organic_results[{title,url,description}]
func (cl *Client) serpsearch(ctx context.Context, e Engine, q string, n int) ([]Hit, error) {
	u := fmt.Sprintf("%s/search?query=%s", serpsearchBase, url.QueryEscape(q))
	raw, err := cl.getJSON(ctx, u, map[string]string{"Authorization": "Bearer " + e.Key})
	if err != nil {
		return nil, err
	}
	var p struct {
		OrganicResults []struct {
			Title       string `json:"title"`
			URL         string `json:"url"`
			Description string `json:"description"`
		} `json:"organic_results"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	hits := make([]Hit, 0, len(p.OrganicResults))
	for _, r := range p.OrganicResults {
		if len(hits) >= n {
			break
		}
		hits = append(hits, Hit{Title: r.Title, URL: r.URL, Content: r.Description})
	}
	return hits, nil
}

// outcrawl: POST /search Bearer {query,limit} -> hits[{title,url,snippet}]
func (cl *Client) outcrawl(ctx context.Context, e Engine, q string, n int) ([]Hit, error) {
	raw, err := cl.postJSON(ctx, outcrawlBase+"/search", map[string]string{"Authorization": "Bearer " + e.Key},
		map[string]any{"query": q, "limit": n})
	if err != nil {
		return nil, err
	}
	var p struct {
		Hits []struct {
			Title   string `json:"title"`
			URL     string `json:"url"`
			Snippet string `json:"snippet"`
		} `json:"hits"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	hits := make([]Hit, 0, len(p.Hits))
	for _, r := range p.Hits {
		if len(hits) >= n {
			break
		}
		hits = append(hits, Hit{Title: r.Title, URL: r.URL, Content: r.Snippet})
	}
	return hits, nil
}

// tinyfish: GET /search?query&domain_type=web X-API-Key -> results[{title,url,snippet}]
func (cl *Client) tinyfish(ctx context.Context, e Engine, q string, n int) ([]Hit, error) {
	u := fmt.Sprintf("%s?query=%s&domain_type=web", tinyfishSearch, url.QueryEscape(q))
	raw, err := cl.getJSON(ctx, u, map[string]string{"X-API-Key": e.Key, "Accept": "application/json"})
	if err != nil {
		return nil, err
	}
	var p struct {
		Results []struct {
			Title   string `json:"title"`
			URL     string `json:"url"`
			Snippet string `json:"snippet"`
		} `json:"results"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	hits := make([]Hit, 0, len(p.Results))
	for _, r := range p.Results {
		if len(hits) >= n {
			break
		}
		hits = append(hits, Hit{Title: r.Title, URL: r.URL, Content: r.Snippet})
	}
	return hits, nil
}

func asString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}
func firstNonEmptyStr(xs ...string) string {
	for _, x := range xs {
		if x != "" {
			return x
		}
	}
	return ""
}

func snip(b []byte) string {
	s := string(b)
	if len(s) > 200 {
		return s[:200]
	}
	return s
}
