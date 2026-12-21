package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"gofreellmapi/internal/provider"
	"gofreellmapi/internal/store"
)

// --- OpenAI Responses API dialect (/v1/responses) ---

type respInputPart struct {
	Type string `json:"type"`
	Text string `json:"text"`
}
type respInputItem struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
	Type    string          `json:"type"`
}

type responsesReq struct {
	Model        string          `json:"model"`
	Input        json.RawMessage `json:"input"`
	Instructions string          `json:"instructions"`
	MaxTokens    interface{}     `json:"max_output_tokens"`
	Stream       bool            `json:"stream"`
}

func (rq *responsesReq) toChat() *provider.ChatRequest {
	req := &provider.ChatRequest{Model: rq.Model, Stream: rq.Stream}
	if n, ok := numFromAny(rq.MaxTokens); ok {
		req.MaxTokens = n
	}
	if strings.TrimSpace(rq.Instructions) != "" {
		req.Messages = append(req.Messages, provider.ChatMessage{Role: "system", Content: rq.Instructions})
	}
	// input: string OR array of items.
	var s string
	if json.Unmarshal(rq.Input, &s) == nil {
		req.Messages = append(req.Messages, provider.ChatMessage{Role: "user", Content: s})
		return req
	}
	var items []respInputItem
	if json.Unmarshal(rq.Input, &items) == nil {
		for _, it := range items {
			role := it.Role
			if role == "" {
				role = "user"
			}
			req.Messages = append(req.Messages, provider.ChatMessage{Role: role, Content: respContentToText(it.Content)})
		}
		return req
	}
	// array of strings?
	var arr []string
	if json.Unmarshal(rq.Input, &arr) == nil {
		req.Messages = append(req.Messages, provider.ChatMessage{Role: "user", Content: strings.Join(arr, "\n")})
	}
	return req
}

func respContentToText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []respInputPart
	if json.Unmarshal(raw, &parts) == nil {
		var b strings.Builder
		for _, p := range parts {
			if p.Type == "text" || p.Type == "input_text" || p.Type == "output_text" || p.Type == "" {
				b.WriteString(p.Text)
			}
		}
		return b.String()
	}
	return string(raw)
}

func numFromAny(v interface{}) (int, bool) {
	switch n := v.(type) {
	case float64:
		return int(n), true
	case int:
		return n, true
	case json.Number:
		i, err := n.Int64()
		return int(i), err == nil
	default:
		return 0, false
	}
}

func (s *Server) responses(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	var in responsesReq
	if err := json.Unmarshal(raw, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	req := in.toChat()
	if in.Stream {
		cands := s.rt.Pick(req.Model)
		if len(cands) == 0 {
			writeErr(w, http.StatusServiceUnavailable, "no providers available")
			return
		}
		s.responsesStream(w, r, cands, req, time.Now())
		return
	}
	s.cached(w, "responses", raw, func(ww http.ResponseWriter) { s.responsesNonStream(ww, r, req) })
}

func (s *Server) responsesNonStream(w http.ResponseWriter, r *http.Request, req *provider.ChatRequest) {
	cands := s.rt.Pick(req.Model)
	if len(cands) == 0 {
		writeErr(w, http.StatusServiceUnavailable, "no providers available")
		return
	}
	start := time.Now()
	for _, p := range cands {
		resp, err := p.Chat(r.Context(), withModel(req, p.ModelID()))
		if err != nil {
			s.rt.Bench(p.Platform(), 15*time.Second)
			continue
		}
		text := ""
		usage := provider.Usage{}
		if len(resp.Choices) > 0 {
			text = contentToText(resp.Choices[0].Message.Content)
		}
		if resp.Usage != nil {
			usage = *resp.Usage
		}
		w.Header().Set("X-Routed-Via", p.Platform()+"/"+p.ModelID())
		_ = s.st.LogRequest(store.RequestLog{Platform: p.Platform(), KeyID: p.KeyID(), ModelID: req.Model, Status: "ok", Input: usage.PromptTokens, Output: usage.CompletionTokens, LatencyMS: time.Since(start).Milliseconds()})
		writeJSON(w, http.StatusOK, map[string]any{
			"id": "resp_" + newMsgID()[4:], "object": "response", "created_at": time.Now().Unix(),
			"model": firstNonEmpty(resp.Model, req.Model), "status": "completed",
			"output": []any{map[string]any{
				"type": "message", "role": "assistant",
				"content": []any{map[string]any{"type": "output_text", "text": text, "annotations": []any{}}},
			}},
			"output_text": text,
			"usage":       map[string]any{"input_tokens": usage.PromptTokens, "output_tokens": usage.CompletionTokens, "total_tokens": usage.TotalTokens},
		})
		return
	}
	_ = s.st.LogRequest(store.RequestLog{ModelID: req.Model, Status: "error", Error: "all providers failed", LatencyMS: time.Since(start).Milliseconds()})
	writeErr(w, http.StatusBadGateway, "all providers failed")
}

func (s *Server) responsesStream(w http.ResponseWriter, r *http.Request, cands []provider.Provider, req *provider.ChatRequest, start time.Time) {
	flusher, _ := w.(http.Flusher)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	id := "resp_" + newMsgID()[4:]
	send := func(event string, data map[string]any) {
		b, _ := json.Marshal(data)
		_, _ = w.Write([]byte("event: " + event + "\ndata: " + string(b) + "\n\n"))
		if flusher != nil {
			flusher.Flush()
		}
	}
	for _, p := range cands {
		send("response.created", map[string]any{"type": "response.created", "response": map[string]any{"id": id, "object": "response", "status": "in_progress", "model": req.Model}})
		full := strings.Builder{}
		err := p.Stream(r.Context(), req, func(data string) error {
			var chunk struct {
				Choices []struct {
					Delta struct {
						Content string `json:"content"`
					} `json:"delta"`
				} `json:"choices"`
			}
			if json.Unmarshal([]byte(data), &chunk) != nil {
				return nil
			}
			for _, ch := range chunk.Choices {
				if ch.Delta.Content != "" {
					full.WriteString(ch.Delta.Content)
					send("response.output_text.delta", map[string]any{"type": "response.output_text.delta", "item_id": id, "delta": ch.Delta.Content})
				}
			}
			return r.Context().Err()
		})
		send("response.completed", map[string]any{"type": "response.completed", "response": map[string]any{
			"id": id, "object": "response", "status": "completed", "model": req.Model,
			"output_text": full.String(),
		}})
		_ = s.st.LogRequest(store.RequestLog{Platform: p.Platform(), KeyID: p.KeyID(), ModelID: req.Model, Status: statusOf(err, r), Output: len(full.String()) / 4, LatencyMS: time.Since(start).Milliseconds()})
		return
	}
}
