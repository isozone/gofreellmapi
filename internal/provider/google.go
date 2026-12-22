package provider

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Google implements the Gemini native wire (generateContent +
// streamGenerateContent at generativelanguage.googleapis.com/v1beta).
// It is NOT OpenAI-compatible: content is sent as Gemini Content/Part shapes,
// tools as functionDeclarations, and responses carry candidates[].
type Google struct {
	platform string
	modelID  string
	apiKey   string
	keyID    int64
	timeout  time.Duration
	http     *http.Client
	base     string
}

const googleAPIBase = "https://generativelanguage.googleapis.com/v1beta"

const (
	thoughtSigTTL   = int64(30 * 60 * 1000) // 30 min
	thoughtSigMax   = 5000
	dummyThoughtSig = "context_engineering_is_the_way_to_go"
)

var (
	thoughtSigMu    sync.Mutex
	thoughtSigCache = map[string]thoughtSigEntry{}
)

type thoughtSigEntry struct {
	sig string
	exp int64
}

func NewGoogle(platform, modelID, apiKey string, timeout time.Duration) *Google {
	return &Google{
		platform: platform, modelID: modelID, apiKey: apiKey, timeout: timeout,
		http: newAdapterClient(timeout),
		base: googleAPIBase,
	}
}

// WithTestBase overrides the upstream base URL (used by tests).
func (g *Google) WithTestBase(u string) *Google { g.base = u; return g }

func (g *Google) Platform() string           { return g.platform }
func (g *Google) ModelID() string            { return g.modelID }
func (g *Google) KeyID() int64               { return g.keyID }
func (g *Google) WithKeyID(id int64) *Google { g.keyID = id; return g }

// — Gemini wire types —

type geminiPart struct {
	Text             string          `json:"text,omitempty"`
	Thought          *bool           `json:"thought,omitempty"`
	InlineData       *geminiInline   `json:"inlineData,omitempty"`
	ThoughtSignature string          `json:"thoughtSignature,omitempty"`
	FunctionCall     *geminiFuncCall `json:"functionCall,omitempty"`
	FunctionResponse *geminiFuncResp `json:"functionResponse,omitempty"`
}

type geminiInline struct {
	MIMEType string `json:"mimeType"`
	Data     string `json:"data"`
}

type geminiFuncCall struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"name"`
	Args any    `json:"args,omitempty"`
}

type geminiFuncResp struct {
	ID       string `json:"id,omitempty"`
	Name     string `json:"name"`
	Response any    `json:"response,omitempty"`
}

type geminiContent struct {
	Role  string       `json:"role"`
	Parts []geminiPart `json:"parts"`
}

type geminiRequest struct {
	Contents          []geminiContent   `json:"contents"`
	SystemInstruction *geminiContent    `json:"systemInstruction,omitempty"`
	GenerationConfig  *geminiGenConfig  `json:"generationConfig,omitempty"`
	Tools             []map[string]any  `json:"tools,omitempty"`
	ToolConfig        *geminiToolConfig `json:"toolConfig,omitempty"`
}

type geminiGenConfig struct {
	Temperature      *float64        `json:"temperature,omitempty"`
	MaxOutputTokens  *int            `json:"maxOutputTokens,omitempty"`
	TopK             *int            `json:"topK,omitempty"`
	TopP             *float64        `json:"topP,omitempty"`
	StopSequences    []string        `json:"stopSequences,omitempty"`
	ResponseMimeType string          `json:"responseMimeType,omitempty"`
	ResponseSchema   any             `json:"responseSchema,omitempty"`
	ThinkingConfig   *geminiThinking `json:"thinkingConfig,omitempty"`
	Seed             *int64          `json:"seed,omitempty"`
	PresencePenalty  *float64        `json:"presencePenalty,omitempty"`
	FrequencyPenalty *float64        `json:"frequencyPenalty,omitempty"`
}

type geminiThinking struct {
	ThinkingBudget  int  `json:"thinkingBudget,omitempty"`
	IncludeThoughts bool `json:"includeThoughts,omitempty"`
}

type geminiToolConfig struct {
	FunctionCallingConfig *geminiFCC `json:"functionCallingConfig,omitempty"`
}

type geminiFCC struct {
	Mode                 string   `json:"mode,omitempty"`
	AllowedFunctionNames []string `json:"allowedFunctionNames,omitempty"`
}

type geminiResponse struct {
	Candidates    []geminiCandidate `json:"candidates"`
	UsageMetadata *geminiUsage      `json:"usageMetadata,omitempty"`
	ModelVersion  string            `json:"modelVersion,omitempty"`
	Error         *geminiErr        `json:"error,omitempty"`
}

type geminiCandidate struct {
	Content      *geminiContent `json:"content,omitempty"`
	FinishReason string         `json:"finishReason,omitempty"`
	Index        int            `json:"index"`
}

type geminiUsage struct {
	PromptTokenCount     int `json:"promptTokenCount"`
	CandidatesTokenCount int `json:"candidatesTokenCount"`
	TotalTokenCount      int `json:"totalTokenCount"`
}

type geminiErr struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Status  string `json:"status"`
}

// — Helpers —

func isGemmaModel(modelID string) bool {
	normalized := strings.ToLower(strings.TrimPrefix(modelID, "models/"))
	for _, p := range []string{"gemma-", "gemma_", ".gemma"} {
		if strings.Contains(normalized, p) {
			return true
		}
	}
	return false
}

func mapGeminiFinishReason(r string) string {
	switch {
	case r == "":
		return "stop"
	case strings.EqualFold(r, "MAX_TOKENS"):
		return "length"
	case strings.EqualFold(r, "SAFETY"), strings.EqualFold(r, "RECITATION"),
		strings.EqualFold(r, "BLOCKLIST"), strings.EqualFold(r, "PROHIBITED_CONTENT"),
		strings.EqualFold(r, "SPII"):
		return "content_filter"
	default:
		return "stop"
	}
}

func rememberThoughtSig(callID, sig, name string, args any) {
	if sig == "" {
		return
	}
	thoughtSigMu.Lock()
	defer thoughtSigMu.Unlock()
	if len(thoughtSigCache) >= thoughtSigMax {
		thoughtSigCache = map[string]thoughtSigEntry{}
	}
	now := time.Now().UnixMilli()
	if callID != "" {
		thoughtSigCache["id:"+callID] = thoughtSigEntry{sig: sig, exp: now + thoughtSigTTL}
	}
	key := "call:" + canonicalArgsKey(name, args)
	thoughtSigCache[key] = thoughtSigEntry{sig: sig, exp: now + thoughtSigTTL}
}

func canonicalArgsKey(name string, args any) string {
	var s string
	switch v := args.(type) {
	case string:
		s = v
	default:
		b, _ := json.Marshal(args)
		s = string(b)
	}
	return fmt.Sprintf("%s:%s", name, s)
}

func recallThoughtSig(callID, name string, args any) string {
	thoughtSigMu.Lock()
	defer thoughtSigMu.Unlock()
	now := time.Now().UnixMilli()
	if callID != "" {
		if e, ok := thoughtSigCache["id:"+callID]; ok && e.exp > now {
			return e.sig
		}
	}
	key := "call:" + canonicalArgsKey(name, args)
	if e, ok := thoughtSigCache[key]; ok && e.exp > now {
		return e.sig
	}
	return ""
}

// — Convert ChatRequest -> geminiRequest —

func (g *Google) toGemini(req *ChatRequest) (*geminiRequest, error) {
	contents := make([]geminiContent, 0, len(req.Messages)+1)
	var systemParts []string

	for _, m := range req.Messages {
		switch m.Role {
		case "system":
			if txt := msgText(m); txt != "" {
				systemParts = append(systemParts, txt)
			}
		case "user":
			parts, err := userToParts(m)
			if err != nil {
				return nil, err
			}
			contents = append(contents, geminiContent{Role: "user", Parts: parts})
		case "assistant":
			parts := assistantToParts(m)
			if len(parts) > 0 {
				contents = append(contents, geminiContent{Role: "model", Parts: parts})
			}
		case "tool":
			txt := msgText(m)
			if txt != "" {
				contents = append(contents, geminiContent{Role: "user", Parts: []geminiPart{{
					FunctionResponse: &geminiFuncResp{
						Name: "tool_response", Response: json.RawMessage(txt),
					},
				}}})
			}
		}
	}

	greq := &geminiRequest{Contents: contents}
	if len(systemParts) > 0 {
		sysText := strings.Join(systemParts, "\n\n")
		if isGemmaModel(g.modelID) {
			greq.Contents = append([]geminiContent{{Role: "user", Parts: []geminiPart{{Text: sysText}}}}, greq.Contents...)
		} else {
			greq.SystemInstruction = &geminiContent{Role: "system", Parts: []geminiPart{{Text: sysText}}}
		}
	}

	if req.MaxTokens > 0 {
		greq.GenerationConfig = &geminiGenConfig{MaxOutputTokens: &req.MaxTokens}
	}
	if req.Temperature != nil {
		if greq.GenerationConfig == nil {
			greq.GenerationConfig = &geminiGenConfig{}
		}
		greq.GenerationConfig.Temperature = req.Temperature
	}

	return greq, nil
}

func msgText(m ChatMessage) string {
	switch c := m.Content.(type) {
	case string:
		return c
	case []any:
		var b strings.Builder
		for _, raw := range c {
			cm, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			if t, ok := cm["type"].(string); ok && t == "text" {
				if ts, ok := cm["text"].(string); ok {
					b.WriteString(ts)
				}
			}
		}
		return b.String()
	}
	return ""
}

func userToParts(m ChatMessage) ([]geminiPart, error) {
	parts := []geminiPart{}
	switch c := m.Content.(type) {
	case string:
		if c != "" {
			parts = append(parts, geminiPart{Text: c})
		}
	case []any:
		for _, raw := range c {
			cm, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			switch cm["type"].(string) {
			case "text":
				if t, ok := cm["text"].(string); ok {
					parts = append(parts, geminiPart{Text: t})
				}
			case "image_url":
				inline, err := imageUrlToInlineData(cm["image_url"])
				if err == nil && inline != nil {
					parts = append(parts, geminiPart{InlineData: inline})
				}
			}
		}
	}
	if len(parts) == 0 {
		parts = []geminiPart{{Text: ""}}
	}
	return parts, nil
}

func imageUrlToInlineData(v any) (*geminiInline, error) {
	var rawURL string
	switch val := v.(type) {
	case string:
		rawURL = val
	case map[string]any:
		if u, ok := val["url"].(string); ok {
			rawURL = u
		}
	}
	if rawURL == "" {
		return nil, nil
	}
	if strings.HasPrefix(rawURL, "data:") {
		rest := strings.TrimPrefix(rawURL, "data:")
		var mime string
		isBase64 := false
		var payload string
		if commaIdx := strings.IndexByte(rest, ','); commaIdx >= 0 {
			meta := rest[:commaIdx]
			payload = rest[commaIdx+1:]
			if strings.HasSuffix(meta, ";base64") {
				isBase64 = true
				mime = strings.TrimSuffix(meta, ";base64")
			} else {
				mime = meta
			}
			if mime == "" {
				mime = "application/octet-stream"
			}
			var data string
			if isBase64 {
				data = payload
			} else {
				b, _ := url.PathUnescape(payload)
				data = base64.StdEncoding.EncodeToString([]byte(b))
			}
			return &geminiInline{MIMEType: mime, Data: data}, nil
		}
	}
	if strings.HasPrefix(rawURL, "http://") || strings.HasPrefix(rawURL, "https://") {
		client := &http.Client{Timeout: 30 * time.Second}
		resp, err := client.Get(rawURL)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		const maxBytes = 8 << 20
		data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes))
		if err != nil {
			return nil, err
		}
		mime := resp.Header.Get("Content-Type")
		if i := strings.IndexByte(mime, ';'); i > 0 {
			mime = strings.TrimSpace(mime[:i])
		}
		if mime == "" {
			mime = "image/jpeg"
		}
		return &geminiInline{MIMEType: mime, Data: base64.StdEncoding.EncodeToString(data)}, nil
	}
	return nil, nil
}

func assistantToParts(m ChatMessage) []geminiPart {
	parts := []geminiPart{}
	if txt := msgText(m); txt != "" {
		parts = append(parts, geminiPart{Text: txt})
	}
	return parts
}

// — Chat —

func (g *Google) Chat(ctx context.Context, req *ChatRequest) (*ChatResponse, error) {
	greq, err := g.toGemini(req)
	if err != nil {
		return nil, err
	}
	body, err := json.Marshal(greq)
	if err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost,
		g.base+"/models/"+g.modelID+":generateContent",
		bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-goog-api-key", g.apiKey)

	resp, err := g.http.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var gr geminiResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&gr); err != nil {
		return nil, fmt.Errorf("google: decode: %w", err)
	}
	if gr.Error != nil {
		return nil, fmt.Errorf("google: %s (code %d)", gr.Error.Message, gr.Error.Code)
	}
	return googleToChatResponse(&gr, g.modelID), nil
}

func googleToChatResponse(gr *geminiResponse, modelID string) *ChatResponse {
	out := &ChatResponse{
		Object: "chat.completion",
		Model:  modelID,
	}
	if gr.UsageMetadata != nil {
		out.Usage = &Usage{
			PromptTokens:     gr.UsageMetadata.PromptTokenCount,
			CompletionTokens: gr.UsageMetadata.CandidatesTokenCount,
			TotalTokens:      gr.UsageMetadata.TotalTokenCount,
		}
	}
	for i, c := range gr.Candidates {
		choice := ChatChoice{Index: i}
		if c.Content != nil {
			choice.Message = geminiToChatMessage(c.Content)
		}
		choice.FinishReason = mapGeminiFinishReason(c.FinishReason)
		out.Choices = append(out.Choices, choice)
	}
	return out
}

func geminiToChatMessage(c *geminiContent) ChatMessage {
	msg := ChatMessage{Role: "assistant"}
	for _, p := range c.Parts {
		if p.Text != "" {
			msg.Content = p.Text
		}
		if p.FunctionCall != nil {
			if fcJSON, err := json.Marshal(p.FunctionCall); err == nil {
				msg.Content = string(fcJSON)
			}
		}
	}
	return msg
}

// — Stream —

func (g *Google) Stream(ctx context.Context, req *ChatRequest, onChunk func(data string) error) error {
	greq, err := g.toGemini(req)
	if err != nil {
		return err
	}
	body, err := json.Marshal(greq)
	if err != nil {
		return err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost,
		g.base+"/models/"+g.modelID+":streamGenerateContent?alt=sse",
		bytes.NewReader(body))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-goog-api-key", g.apiKey)
	httpReq.Header.Set("Accept", "text/event-stream")

	resp, err := g.http.Do(httpReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	dec := json.NewDecoder(resp.Body)
	emittedFinish := false
	sawToolCalls := false
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		var gr geminiResponse
		if err := dec.Decode(&gr); err != nil {
			if err == io.EOF {
				break
			}
			return err
		}
		if gr.Error != nil {
			return fmt.Errorf("google stream: %s", gr.Error.Message)
		}
		for _, c := range gr.Candidates {
			if c.Content == nil {
				continue
			}
			for _, p := range c.Content.Parts {
				if p.Text == "" && p.FunctionCall == nil {
					continue
				}
				delta := map[string]any{}
				if p.Text != "" {
					delta["content"] = p.Text
				}
				if p.FunctionCall != nil {
					sawToolCalls = true
					rememberThoughtSig(p.FunctionCall.ID, p.ThoughtSignature, p.FunctionCall.Name, p.FunctionCall.Args)
					delta["tool_calls"] = []map[string]any{{
						"id":       p.FunctionCall.ID,
						"function": map[string]any{"name": p.FunctionCall.Name, "arguments": p.FunctionCall.Args},
					}}
				}
				ch := map[string]any{
					"id":     "google-stream",
					"object": "chat.completion.chunk",
					"model":  g.modelID,
					"choices": []map[string]any{{
						"index":         0,
						"delta":         delta,
						"finish_reason": nil,
					}},
				}
				if b, err := json.Marshal(ch); err == nil {
					if err := onChunk(string(b)); err != nil {
						return err
					}
				}
			}
			if c.FinishReason != "" && !emittedFinish {
				emittedFinish = true
				fr := mapGeminiFinishReason(c.FinishReason)
				if sawToolCalls {
					fr = "tool_calls"
				}
				ch := map[string]any{
					"id":     "google-stream",
					"object": "chat.completion.chunk",
					"model":  g.modelID,
					"choices": []map[string]any{{
						"index":         0,
						"delta":         map[string]any{},
						"finish_reason": fr,
					}},
				}
				if b, err := json.Marshal(ch); err == nil {
					if err := onChunk(string(b)); err != nil {
						return err
					}
				}
				return nil
			}
		}
	}
	if !emittedFinish {
		return fmt.Errorf("google: stream ended unexpectedly (no finish_reason)")
	}
	return nil
}

func (g *Google) WithKeyID0() *Google { g.keyID = 0; return g }
