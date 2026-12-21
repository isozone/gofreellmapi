package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"gofreellmapi/internal/provider"
	"gofreellmapi/internal/store"
)

// --- Google Gemini dialect (/v1beta/models/{model}:generateContent) ---

type gemPart struct {
	Text string          `json:"text"`
	Data json.RawMessage `json:"data,omitempty"`
}
type gemContent struct {
	Role  string    `json:"role"`
	Parts []gemPart `json:"parts"`
}
type gemReq struct {
	Contents          []gemContent `json:"contents"`
	SystemInstruction struct {
		Parts []gemPart `json:"parts"`
	} `json:"systemInstruction"`
	GenerationConfig struct {
		MaxOutputTokens int      `json:"maxOutputTokens"`
		Temperature     *float64 `json:"temperature"`
	} `json:"generationConfig"`
}

func gemText(cs []gemContent) []string {
	var out []string
	for _, c := range cs {
		var b strings.Builder
		for _, p := range c.Parts {
			b.WriteString(p.Text)
		}
		role := c.Role
		if role == "model" {
			role = "assistant"
		} else if role == "" {
			role = "user"
		}
		out = append(out, role+"\x00"+b.String())
	}
	return out
}

func (g *gemReq) toChat(model string) *provider.ChatRequest {
	req := &provider.ChatRequest{Model: model, MaxTokens: g.GenerationConfig.MaxOutputTokens, Temperature: g.GenerationConfig.Temperature}
	var sys strings.Builder
	for _, p := range g.SystemInstruction.Parts {
		sys.WriteString(p.Text)
	}
	if sys.Len() > 0 {
		req.Messages = append(req.Messages, provider.ChatMessage{Role: "system", Content: sys.String()})
	}
	for _, entry := range gemText(g.Contents) {
		i := strings.IndexByte(entry, 0)
		role, text := entry[:i], entry[i+1:]
		req.Messages = append(req.Messages, provider.ChatMessage{Role: role, Content: text})
	}
	return req
}

// geminiDispatch routes /v1beta/models/... to list or generate/stream.
func (s *Server) geminiDispatch(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/v1beta/models")
	rest = strings.TrimPrefix(rest, "/")
	// list: GET /v1beta/models
	if r.Method == http.MethodGet && (rest == "" || rest == "/") {
		s.geminiList(w, r)
		return
	}
	// {model}:{action}
	seg := strings.SplitN(rest, "/", 2)[0]
	idx := strings.Index(seg, ":")
	if idx < 0 {
		writeErr(w, http.StatusNotFound, "expected {model}:generateContent or :streamGenerateContent")
		return
	}
	model := seg[:idx]
	action := seg[idx+1:]
	switch action {
	case "generateContent":
		s.geminiGenerate(w, r, model, false)
	case "streamGenerateContent":
		s.geminiGenerate(w, r, model, true)
	default:
		writeErr(w, http.StatusNotFound, "unknown Gemini action "+action)
	}
}

func (s *Server) geminiList(w http.ResponseWriter, r *http.Request) {
	out := make([]map[string]any, 0)
	for _, m := range s.reg.Models() {
		out = append(out, map[string]any{"name": "models/" + m, "supportedGenerationMethods": []string{"generateContent", "streamGenerateContent"}})
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": out})
}

func (s *Server) geminiGenerate(w http.ResponseWriter, r *http.Request, model string, stream bool) {
	var in gemReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20)).Decode(&in); err != nil {
		writeGemErr(w, http.StatusBadRequest, "Invalid JSON")
		return
	}
	req := in.toChat(model)
	cands := s.rt.Pick(model)
	if len(cands) == 0 {
		writeGemErr(w, http.StatusServiceUnavailable, "no providers available for model")
		return
	}
	start := time.Now()
	if stream {
		s.geminiStream(w, r, cands, req, model, start)
		return
	}
	for _, p := range cands {
		resp, err := p.Chat(r.Context(), withModel(req, p.ModelID()))
		if err != nil {
			s.rt.Bench(p.Platform(), 15*time.Second)
			continue
		}
		text, finish := "", "STOP"
		usage := provider.Usage{}
		if len(resp.Choices) > 0 {
			text = contentToText(resp.Choices[0].Message.Content)
			if fr := resp.Choices[0].FinishReason; fr != "" {
				finish = gemFinish(fr)
			}
		}
		if resp.Usage != nil {
			usage = *resp.Usage
		}
		w.Header().Set("X-Routed-Via", p.Platform()+"/"+p.ModelID())
		_ = s.st.LogRequest(store.RequestLog{Platform: p.Platform(), KeyID: p.KeyID(), ModelID: model, Status: "ok", Input: usage.PromptTokens, Output: usage.CompletionTokens, LatencyMS: time.Since(start).Milliseconds()})
		writeJSON(w, http.StatusOK, map[string]any{
			"candidates": []any{map[string]any{
				"content":      map[string]any{"role": "model", "parts": []any{map[string]any{"text": text}}},
				"finishReason": finish,
			}},
			"usageMetadata": map[string]any{"promptTokenCount": usage.PromptTokens, "candidatesTokenCount": usage.CompletionTokens, "totalTokenCount": usage.TotalTokens},
		})
		return
	}
	_ = s.st.LogRequest(store.RequestLog{ModelID: model, Status: "error", Error: "all providers failed", LatencyMS: time.Since(start).Milliseconds()})
	writeGemErr(w, http.StatusBadGateway, "all providers failed")
}

func (s *Server) geminiStream(w http.ResponseWriter, r *http.Request, cands []provider.Provider, req *provider.ChatRequest, model string, start time.Time) {
	flusher, _ := w.(http.Flusher)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	for _, p := range cands {
		err := p.Stream(r.Context(), req, func(data string) error {
			var chunk struct {
				Choices []struct {
					Delta struct {
						Content string `json:"content"`
					} `json:"delta"`
					FinishReason *string `json:"finish_reason"`
				} `json:"choices"`
				Usage *provider.Usage `json:"usage"`
			}
			if json.Unmarshal([]byte(data), &chunk) != nil {
				return nil
			}
			var parts []any
			usage := map[string]int{}
			for _, ch := range chunk.Choices {
				if ch.Delta.Content != "" {
					parts = append(parts, map[string]any{"text": ch.Delta.Content})
				}
			}
			if chunk.Usage != nil {
				usage["promptTokenCount"] = chunk.Usage.PromptTokens
				usage["candidatesTokenCount"] = chunk.Usage.CompletionTokens
			}
			body := map[string]any{"candidates": []any{map[string]any{
				"content": map[string]any{"role": "model", "parts": parts},
			}}}
			if len(usage) > 0 {
				body["usageMetadata"] = usage
			}
			b, _ := json.Marshal(body)
			_, _ = w.Write([]byte("data: " + string(b) + "\n\n"))
			if flusher != nil {
				flusher.Flush()
			}
			return r.Context().Err()
		})
		_ = s.st.LogRequest(store.RequestLog{Platform: p.Platform(), KeyID: p.KeyID(), ModelID: model, Status: statusOf(err, r), LatencyMS: time.Since(start).Milliseconds()})
		return
	}
}

func gemFinish(fr string) string {
	switch fr {
	case "length":
		return "MAX_TOKENS"
	case "content_filter":
		return "SAFETY"
	default:
		return "STOP"
	}
}

func writeGemErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]any{"error": map[string]any{"code": code, "message": zhErrorText(msg), "status": http.StatusText(code)}})
}
