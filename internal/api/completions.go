package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"gofreellmapi/internal/logx"
	"gofreellmapi/internal/provider"
	"gofreellmapi/internal/store"
)

// POST /v1/completions — legacy OpenAI text-completions dialect, mapped onto the
// chat adapter (prompt -> single user message).
func (s *Server) completions(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	var in struct {
		Model     string          `json:"model"`
		Prompt    json.RawMessage `json:"prompt"`
		MaxTokens int             `json:"max_tokens"`
		Stream    bool            `json:"stream"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	req := &provider.ChatRequest{Model: in.Model, MaxTokens: in.MaxTokens}
	req.Messages = []provider.ChatMessage{{Role: "user", Content: promptToText(in.Prompt)}}

	s.cached(w, "completions", raw, func(ww http.ResponseWriter) {
		cands := s.rt.Pick(req.Model)
		if len(cands) == 0 {
			writeErr(ww, http.StatusServiceUnavailable, "no providers available")
			return
		}
		start := time.Now()
		for _, p := range cands {
			resp, err := p.Chat(r.Context(), withModel(req, p.ModelID()))
			if err != nil {
				s.rt.Bench(p.Platform(), 15*time.Second)
				if s.logStore != nil {
					s.logStore.Append(logx.Entry{Level: "warn", Source: "routing", Provider: p.Platform(), Model: req.Model, Message: "completions bench: " + err.Error()})
				}
				continue
			}
			text, finish := "", "stop"
			var usage provider.Usage
			if len(resp.Choices) > 0 {
				text = contentToText(resp.Choices[0].Message.Content)
				finish = resp.Choices[0].FinishReason
			}
			if resp.Usage != nil {
				usage = *resp.Usage
			}
			ww.Header().Set("X-Routed-Via", p.Platform()+"/"+p.ModelID())
			_ = s.st.LogRequest(store.RequestLog{Platform: p.Platform(), KeyID: p.KeyID(), ModelID: req.Model, Status: "ok", Input: usage.PromptTokens, Output: usage.CompletionTokens, LatencyMS: time.Since(start).Milliseconds()})
			writeJSON(ww, http.StatusOK, map[string]any{
				"id": "cmpl-" + newMsgID()[4:], "object": "text_completion", "created": time.Now().Unix(),
				"model":   firstNonEmpty(resp.Model, req.Model),
				"choices": []any{map[string]any{"index": 0, "text": text, "finish_reason": finish}},
				"usage":   map[string]any{"prompt_tokens": usage.PromptTokens, "completion_tokens": usage.CompletionTokens, "total_tokens": usage.TotalTokens},
			})
			return
		}
		_ = s.st.LogRequest(store.RequestLog{ModelID: req.Model, Status: "error", Error: "all providers failed", LatencyMS: time.Since(start).Milliseconds()})
		writeErr(ww, http.StatusBadGateway, "all providers failed")
	})
}

func promptToText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var arr []string
	if json.Unmarshal(raw, &arr) == nil {
		return strings.Join(arr, "\n")
	}
	return string(raw)
}
