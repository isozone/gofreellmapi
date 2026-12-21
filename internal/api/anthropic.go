package api

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"gofreellmapi/internal/provider"
	"gofreellmapi/internal/store"
)

// --- Anthropic Messages API dialect (/v1/messages) ---

type anthContentPart struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type anthMsg struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
}

type anthReq struct {
	Model       string          `json:"model"`
	System      json.RawMessage `json:"system"`
	Messages    []anthMsg       `json:"messages"`
	MaxTokens   int             `json:"max_tokens"`
	Temperature *float64        `json:"temperature"`
	Stream      bool            `json:"stream"`
}

// flattenContent accepts a JSON string or an array of {type:text,...} blocks and
// returns the concatenated text (tool/image blocks are skipped in this dialect).
func flattenContent(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []anthContentPart
	if json.Unmarshal(raw, &parts) == nil {
		var b strings.Builder
		for _, p := range parts {
			if p.Type == "text" || p.Type == "" {
				b.WriteString(p.Text)
			}
		}
		return b.String()
	}
	return ""
}

func (a *anthReq) toChat() *provider.ChatRequest {
	req := &provider.ChatRequest{Model: a.Model, Stream: a.Stream, MaxTokens: a.MaxTokens, Temperature: a.Temperature}
	if sys := flattenContent(a.System); sys != "" {
		req.Messages = append(req.Messages, provider.ChatMessage{Role: "system", Content: sys})
	}
	for _, m := range a.Messages {
		role := m.Role
		if role == "system" {
			role = "user" // Anthropic folds system separately; keep it safe
		}
		req.Messages = append(req.Messages, provider.ChatMessage{Role: role, Content: flattenContent(m.Content)})
	}
	return req
}

func newMsgID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return "msg_" + hex.EncodeToString(b)
}

func mapStopReason(fr string) string {
	switch fr {
	case "length":
		return "max_tokens"
	case "stop", "":
		return "end_turn"
	case "tool_calls":
		return "tool_use"
	default:
		return "end_turn"
	}
}

func contentToText(c interface{}) string {
	switch v := c.(type) {
	case string:
		return v
	default:
		b, _ := json.Marshal(v)
		return string(b)
	}
}

func (s *Server) anthMessages(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	var in anthReq
	if err := json.Unmarshal(raw, &in); err != nil {
		writeAnthErr(w, http.StatusBadRequest, "invalid_request_error", "invalid JSON")
		return
	}
	req := in.toChat()
	if in.Stream {
		cands := s.rt.Pick(req.Model)
		if len(cands) == 0 {
			cands = s.pick(req.Model, func(p provider.Provider) bool { return true })
		}
		if len(cands) == 0 {
			writeAnthErr(w, http.StatusServiceUnavailable, "overloaded_error", "no providers available for model")
			return
		}
		s.anthStream(w, r, cands, req)
		return
	}
	s.cached(w, "messages", raw, func(ww http.ResponseWriter) { s.anthNonStream(ww, r, req) })
}

func (s *Server) anthNonStream(w http.ResponseWriter, r *http.Request, req *provider.ChatRequest) {
	cands := s.rt.Pick(req.Model)
	if len(cands) == 0 {
		// fall back to any provider that isn't benched (model aliasing)
		cands = s.pick(req.Model, func(p provider.Provider) bool { return true })
	}
	if len(cands) == 0 {
		writeAnthErr(w, http.StatusServiceUnavailable, "overloaded_error", "no providers available for model")
		return
	}
	start := time.Now()
	for _, p := range cands {
		resp, err := p.Chat(r.Context(), withModel(req, p.ModelID()))
		if err != nil {
			s.rt.Bench(p.Platform(), 15*time.Second)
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
		w.Header().Set("X-Routed-Via", p.Platform()+"/"+p.ModelID())
		_ = s.st.LogRequest(store.RequestLog{Platform: p.Platform(), KeyID: p.KeyID(), ModelID: req.Model, Status: "ok", Input: usage.PromptTokens, Output: usage.CompletionTokens, LatencyMS: time.Since(start).Milliseconds()})
		writeJSON(w, http.StatusOK, map[string]any{
			"id": newMsgID(), "type": "message", "role": "assistant",
			"content":     []any{map[string]any{"type": "text", "text": text}},
			"model":       firstNonEmpty(resp.Model, req.Model),
			"stop_reason": mapStopReason(finish), "stop_sequence": nil,
			"usage": map[string]any{"input_tokens": usage.PromptTokens, "output_tokens": usage.CompletionTokens},
		})
		return
	}
	_ = s.st.LogRequest(store.RequestLog{ModelID: req.Model, Status: "error", Error: "all providers failed", LatencyMS: time.Since(start).Milliseconds()})
	writeAnthErr(w, http.StatusBadGateway, "api_error", "all providers failed")
}

func (s *Server) anthStream(w http.ResponseWriter, r *http.Request, cands []provider.Provider, req *provider.ChatRequest) {
	flusher, _ := w.(http.Flusher)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("anthropic-version", "2023-06-01")

	send := func(event string, data map[string]any) {
		b, _ := json.Marshal(data)
		_, _ = w.Write([]byte("event: " + event + "\ndata: " + string(b) + "\n\n"))
		if flusher != nil {
			flusher.Flush()
		}
	}
	start := time.Now()
	msgID := newMsgID()
	for _, p := range cands {
		// Emit message_start + content_block_start up-front for this attempt.
		send("message_start", map[string]any{"type": "message_start", "message": map[string]any{
			"id": msgID, "type": "message", "role": "assistant", "content": []any{}, "model": req.Model,
			"stop_reason": nil, "stop_sequence": nil, "usage": map[string]any{"input_tokens": 0, "output_tokens": 0},
		}})
		send("content_block_start", map[string]any{"type": "content_block_start", "index": 0,
			"content_block": map[string]any{"type": "text", "text": ""}})

		sawDelta := false
		var usage provider.Usage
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
			if chunk.Usage != nil {
				usage = *chunk.Usage
			}
			for _, ch := range chunk.Choices {
				if ch.Delta.Content != "" {
					sawDelta = true
					send("content_block_delta", map[string]any{"type": "content_block_delta", "index": 0,
						"delta": map[string]any{"type": "text_delta", "text": ch.Delta.Content}})
				}
			}
			return r.Context().Err()
		})
		if !sawDelta && err != nil {
			// No bytes from this provider: rewind headers isn't possible; bench and
			// try the next, but since we already opened the stream, surface an error event.
			send("error", map[string]any{"type": "error", "error": map[string]any{"type": "overloaded_error", "message": err.Error()}})
			s.rt.Bench(p.Platform(), 15*time.Second)
			return
		}
		send("content_block_stop", map[string]any{"type": "content_block_stop", "index": 0})
		send("message_delta", map[string]any{"type": "message_delta",
			"delta": map[string]any{"stop_reason": mapStopReason(stopOf(err, sawDelta)), "stop_sequence": nil},
			"usage": map[string]any{"output_tokens": usage.CompletionTokens}})
		send("message_stop", map[string]any{"type": "message_stop"})
		_ = s.st.LogRequest(store.RequestLog{Platform: p.Platform(), KeyID: p.KeyID(), ModelID: req.Model, Status: statusOf(err, r), Input: usage.PromptTokens, Output: usage.CompletionTokens, LatencyMS: time.Since(start).Milliseconds()})
		return
	}
}

func stopOf(err error, saw bool) string {
	if err != nil && saw {
		return "length"
	}
	return "stop"
}
func statusOf(err error, r *http.Request) string {
	if err != nil && r.Context().Err() == nil {
		return "error"
	}
	return "ok"
}
func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func writeAnthErr(w http.ResponseWriter, code int, typ, msg string) {
	writeJSON(w, code, map[string]any{"type": "error", "error": map[string]any{"type": typ, "message": zhErrorText(msg)}})
}
