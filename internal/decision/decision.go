// Package decision ports llmfree's typed decision models (/v1/decisions): a
// model answers choice/noul/score questions about a piece of state. halx (HAL-X
// THX-01) and aisense (AI SENSE clef/nimble/tev1) are keyless and the only two
// the live instance holds; other decision platforms remain unported.
package decision

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Question struct {
	Type         string             `json:"type"` // choice | noul | score
	Instructions json.RawMessage    `json:"instructions"`
	Criteria     map[string]*string `json:"criteria,omitempty"`
}

// Field is a single extraction target: a text/number value the model must pull
// from state.
type Field struct {
	Type        string `json:"type"` // text | number
	Description string `json:"description,omitempty"`
}

type Request struct {
	Model     string              `json:"model"`
	State     json.RawMessage     `json:"state"`
	Questions map[string]Question `json:"questions,omitempty"`
	Fields    map[string]Field    `json:"fields,omitempty"`
}

type Answer struct {
	Type   string   `json:"type"`
	Choice *string  `json:"choice,omitempty"`
	Noul   *float64 `json:"noul,omitempty"`
	Score  *float64 `json:"score,omitempty"`
}

type Usage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

type Response struct {
	Model        string            `json:"model"`
	Answers      map[string]Answer `json:"answers"`
	Usage        Usage             `json:"usage"`
	ModelVersion string            `json:"model_version,omitempty"`
}

// Engine names a configured decision backend.
type Engine struct {
	Platform string // halx | aisense | cloudflare
	ModelID  string
	Key      string // decrypted credential (cloudflare: "account:token")
}

type Client struct{ hc *http.Client }

var (
	halxURL    = "https://api.hal-x.ai/v1/systemone"
	aisenseURL = "https://aisenseapi.com/services/v1/decide"
)

func NewClient() *Client { return &Client{hc: &http.Client{Timeout: 60 * time.Second}} }

// Run tries engines in priority order; returns the first validated answer set.
type FieldAnswer struct {
	Type  string          `json:"type"`
	Value json.RawMessage `json:"value"`
}

type ExtractResponse struct {
	Model     string                 `json:"model"`
	Answers   map[string]FieldAnswer `json:"answers"`
	Usage     Usage                  `json:"usage"`
	Truncated bool                   `json:"truncated,omitempty"`
}

var cloudflareRunBase = "https://api.cloudflare.com/client/v4/accounts/"

// Extract routes typed field extraction (currently cloudflare Clairic).
func (cl *Client) Extract(ctx context.Context, req *Request, engines []Engine) (*ExtractResponse, error) {
	var lastErr error
	for _, e := range engines {
		if e.Platform != "cloudflare" {
			lastErr = fmt.Errorf("no extraction adapter for %q", e.Platform)
			continue
		}
		resp, err := cl.cloudflareExtract(ctx, e, req)
		if err != nil {
			lastErr = err
			continue
		}
		if verr := validateFields(resp, e.ModelID, req); verr != nil {
			lastErr = verr
			continue
		}
		return resp, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no extraction engines configured")
	}
	return nil, lastErr
}

// cloudflareExtract: key is "account_id:api_token"; POST .../ai/run/{model}.
func (cl *Client) cloudflareExtract(ctx context.Context, e Engine, req *Request) (*ExtractResponse, error) {
	acc, token := splitCFKey(e.Key)
	if acc == "" {
		return nil, fmt.Errorf("cloudflare key must be 'account_id:api_token'")
	}
	url := cloudflareRunBase + acc + "/ai/run/" + e.ModelID
	raw, err := cl.post(ctx, url, map[string]any{
		"model":  "clairic",
		"state":  stateValue(req.State),
		"fields": req.Fields,
	}, token)
	if err != nil {
		return nil, err
	}
	var j struct {
		Success bool `json:"success"`
		Result  *struct {
			Model     string                 `json:"model"`
			Answers   map[string]FieldAnswer `json:"answers"`
			Usage     Usage                  `json:"usage"`
			Truncated bool                   `json:"truncated"`
		} `json:"result"`
	}
	if err := json.Unmarshal(raw, &j); err != nil {
		return nil, fmt.Errorf("cloudflare decode: %w", err)
	}
	if !j.Success || j.Result == nil {
		return nil, fmt.Errorf("cloudflare returned no result")
	}
	return &ExtractResponse{Model: j.Result.Model, Answers: j.Result.Answers, Usage: j.Result.Usage, Truncated: j.Result.Truncated}, nil
}

func splitCFKey(key string) (acc, token string) {
	for i := 0; i < len(key); i++ {
		if key[i] == ':' {
			return key[:i], key[i+1:]
		}
	}
	return "", ""
}

func stateValue(raw json.RawMessage) any {
	var v any
	if json.Unmarshal(raw, &v) == nil {
		return v
	}
	return string(raw)
}

func validateFields(resp *ExtractResponse, model string, req *Request) error {
	last := model
	for i := 0; i < len(model); i++ {
		if model[len(model)-1-i] == '/' {
			last = model[len(model)-i:]
			break
		}
	}
	if resp.Model != last && !strings.HasPrefix(resp.Model, last) && !strings.HasPrefix(last, resp.Model) {
		return fmt.Errorf("cloudflare returned model %q want %q", resp.Model, last)
	}
	for id, f := range req.Fields {
		a, ok := resp.Answers[id]
		if !ok || a.Type != f.Type || len(a.Value) == 0 {
			return fmt.Errorf("cloudflare missing typed field %q", id)
		}
		switch f.Type {
		case "text":
			var s *string
			if json.Unmarshal(a.Value, &s) != nil {
				return fmt.Errorf("field %q not text", id)
			}
		case "number":
			var num *float64
			if json.Unmarshal(a.Value, &num) != nil {
				return fmt.Errorf("field %q not number", id)
			}
		default:
			return fmt.Errorf("unknown field type %q", f.Type)
		}
	}
	return nil
}

func (cl *Client) Run(ctx context.Context, req *Request, engines []Engine) (*Response, error) {
	var lastErr error
	for _, e := range engines {
		var resp *Response
		var err error
		switch e.Platform {
		case "halx":
			resp, err = cl.halx(ctx, e.ModelID, req)
		case "aisense":
			resp, err = cl.aisense(ctx, e.ModelID, req)
		default:
			err = fmt.Errorf("no decision adapter for %q", e.Platform)
		}
		if err != nil {
			lastErr = err
			continue
		}
		if verr := validate(resp, e.ModelID, req); verr != nil {
			lastErr = verr
			continue
		}
		return resp, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no decision engines configured")
	}
	return nil, lastErr
}

func (cl *Client) post(ctx context.Context, url string, body any, auth string) (json.RawMessage, error) {
	b, _ := json.Marshal(body)
	httpReq, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if auth != "" {
		httpReq.Header.Set("Authorization", "Bearer "+auth)
	}
	httpReq = httpReq.WithContext(ctx)
	resp, err := cl.hc.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("decision upstream %d: %s", resp.StatusCode, snip(raw))
	}
	return raw, nil
}

// halx: POST /v1/systemone, model must be THX-01, questions flattened with a
// `question` string.
func (cl *Client) halx(ctx context.Context, modelID string, req *Request) (*Response, error) {
	if modelID != "THX-01" {
		return nil, fmt.Errorf("unsupported HAL-X model %q", modelID)
	}
	qs := map[string]any{}
	for id, q := range req.Questions {
		entry := map[string]any{"type": q.Type, "question": instructionsToString(q.Instructions)}
		if q.Criteria != nil {
			entry["criteria"] = q.Criteria
		}
		qs[id] = entry
	}
	raw, err := cl.post(ctx, halxURL, map[string]any{
		"model": modelID, "state": stateToString(req.State), "questions": qs,
	}, "")
	if err != nil {
		return nil, err
	}
	return parse(raw)
}

// aisense: POST /services/v1/decide, model in clef|nimble|tev1, state is an
// object (wraps a bare string as {message}), questions pass through.
func (cl *Client) aisense(ctx context.Context, modelID string, req *Request) (*Response, error) {
	switch modelID {
	case "clef", "nimble", "tev1":
	default:
		return nil, fmt.Errorf("unsupported AI SENSE model %q", modelID)
	}
	var state any
	if err := json.Unmarshal(req.State, &state); err != nil {
		state = map[string]any{"message": string(req.State)}
	}
	if s, ok := state.(string); ok {
		state = map[string]any{"message": s}
	}
	raw, err := cl.post(ctx, aisenseURL, map[string]any{
		"model": modelID, "state": state, "questions": req.Questions,
	}, "")
	if err != nil {
		return nil, err
	}
	return parse(raw)
}

func parse(raw json.RawMessage) (*Response, error) {
	var j struct {
		Model        string            `json:"model"`
		Error        json.RawMessage   `json:"error"`
		Answers      map[string]Answer `json:"answers"`
		Usage        Usage             `json:"usage"`
		ModelVersion string            `json:"model_version"`
	}
	if err := json.Unmarshal(raw, &j); err != nil {
		return nil, fmt.Errorf("decision decode: %w", err)
	}
	if j.Error != nil && string(j.Error) != "null" {
		return nil, fmt.Errorf("decision upstream error")
	}
	return &Response{Model: j.Model, Answers: j.Answers, Usage: j.Usage, ModelVersion: j.ModelVersion}, nil
}

// validate mirrors checkedDecisionResult: right model echoed, every requested
// question answered with the matching type and an in-domain value.
func validate(resp *Response, model string, req *Request) error {
	if resp.Model != model {
		return fmt.Errorf("decision returned model %q want %q", resp.Model, model)
	}
	for id, q := range req.Questions {
		a, ok := resp.Answers[id]
		if !ok || a.Type != q.Type {
			return fmt.Errorf("decision omitted typed answer for %q", id)
		}
		switch q.Type {
		case "choice":
			if a.Choice == nil || q.Criteria == nil {
				return fmt.Errorf("invalid choice answer for %q", id)
			}
			if _, exists := q.Criteria[*a.Choice]; !exists {
				return fmt.Errorf("choice %q not in criteria for %q", *a.Choice, id)
			}
		case "noul":
			if a.Noul == nil || *a.Noul < 0 || *a.Noul > 1 {
				return fmt.Errorf("invalid noul for %q", id)
			}
		case "score":
			if a.Score == nil {
				return fmt.Errorf("invalid score for %q", id)
			}
		default:
			return fmt.Errorf("unknown question type %q", q.Type)
		}
	}
	return nil
}

func instructionsToString(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	return string(raw)
}
func stateToString(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	return string(raw)
}
func snip(b []byte) string {
	s := string(b)
	if len(s) > 200 {
		return s[:200]
	}
	return s
}
