package api

import (
	"encoding/json"
	"io"
	"net/http"
	"time"

	"gofreellmapi/internal/provider"
	"gofreellmapi/internal/store"
)

// --- Ollama-native emulation (/api/*) ---
// Lets Ollama clients (open-webui, etc.) drive the gateway. Guarded by the same
// unified token (Authorization: Bearer or x-api-key).

type ollamaMsg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func ollamaTime() string { return time.Now().UTC().Format(time.RFC3339Nano) }

func (s *Server) ollamaTags(w http.ResponseWriter, r *http.Request) {
	models := make([]map[string]any, 0)
	for _, m := range s.reg.Models() {
		models = append(models, map[string]any{"name": m, "model": m, "modified_at": ollamaTime(), "size": 0})
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": models})
}

func (s *Server) ollamaVersion(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"version": "0.3.0"})
}

// ollamaChat handles /api/chat; /api/generate shares the core with prompt->msg.
func (s *Server) ollamaChat(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	var in struct {
		Model    string      `json:"model"`
		Messages []ollamaMsg `json:"messages"`
		Prompt   string      `json:"prompt"`
		System   string      `json:"system"`
		Stream   *bool       `json:"stream"`
		Options  struct {
			Temperature *float64 `json:"temperature"`
			NumPredict  *int     `json:"num_predict"`
		} `json:"options"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	req := &provider.ChatRequest{Model: in.Model, Temperature: in.Options.Temperature}
	if in.Options.NumPredict != nil && *in.Options.NumPredict > 0 {
		req.MaxTokens = *in.Options.NumPredict
	}
	if in.System != "" {
		req.Messages = append(req.Messages, provider.ChatMessage{Role: "system", Content: in.System})
	}
	if len(in.Messages) > 0 {
		for _, m := range in.Messages {
			req.Messages = append(req.Messages, provider.ChatMessage{Role: m.Role, Content: m.Content})
		}
	} else if in.Prompt != "" {
		req.Messages = append(req.Messages, provider.ChatMessage{Role: "user", Content: in.Prompt})
	}
	stream := in.Stream == nil || *in.Stream // Ollama defaults to streaming
	cands := s.rt.Pick(req.Model)
	if len(cands) == 0 {
		writeErr(w, http.StatusServiceUnavailable, "no providers available")
		return
	}
	if !stream {
		s.ollamaNonStream(w, r, cands, req, in.Prompt != "")
		return
	}
	s.ollamaStream(w, r, cands, req, in.Prompt != "")
}

func (s *Server) ollamaNonStream(w http.ResponseWriter, r *http.Request, cands []provider.Provider, req *provider.ChatRequest, isGenerate bool) {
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
		_ = s.st.LogRequest(store.RequestLog{Platform: p.Platform(), KeyID: p.KeyID(), ModelID: req.Model, Status: "ok", Input: usage.PromptTokens, Output: usage.CompletionTokens, LatencyMS: time.Since(start).Milliseconds()})
		out := map[string]any{
			"model": req.Model, "created_at": ollamaTime(), "done": true,
			"prompt_eval_count": usage.PromptTokens, "eval_count": usage.CompletionTokens,
			"total_duration": time.Since(start).Microseconds() * 1000,
		}
		if isGenerate {
			out["response"] = text
		} else {
			out["message"] = map[string]any{"role": "assistant", "content": text}
		}
		writeJSON(w, http.StatusOK, out)
		return
	}
	_ = s.st.LogRequest(store.RequestLog{ModelID: req.Model, Status: "error", Error: "all providers failed", LatencyMS: time.Since(start).Milliseconds()})
	writeErr(w, http.StatusBadGateway, "all providers failed")
}

func (s *Server) ollamaStream(w http.ResponseWriter, r *http.Request, cands []provider.Provider, req *provider.ChatRequest, isGenerate bool) {
	flusher, _ := w.(http.Flusher)
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.WriteHeader(http.StatusOK)
	start := time.Now()
	emit := func(obj map[string]any) {
		b, _ := json.Marshal(obj)
		_, _ = w.Write(append(b, '\n'))
		if flusher != nil {
			flusher.Flush()
		}
	}
	for _, p := range cands {
		saw := false
		usage := provider.Usage{}
		err := p.Stream(r.Context(), req, func(data string) error {
			var chunk struct {
				Choices []struct {
					Delta struct {
						Content string `json:"content"`
					} `json:"delta"`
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
					saw = true
					o := map[string]any{"model": req.Model, "created_at": ollamaTime(), "done": false}
					if isGenerate {
						o["response"] = ch.Delta.Content
					} else {
						o["message"] = map[string]any{"role": "assistant", "content": ch.Delta.Content}
					}
					emit(o)
				}
			}
			return r.Context().Err()
		})
		if !saw && err != nil {
			s.rt.Bench(p.Platform(), 15*time.Second)
			continue // try next provider only if nothing streamed yet
		}
		done := map[string]any{
			"model": req.Model, "created_at": ollamaTime(), "done": true,
			"prompt_eval_count": usage.PromptTokens, "eval_count": usage.CompletionTokens,
			"total_duration": time.Since(start).Microseconds() * 1000,
		}
		if !isGenerate {
			done["message"] = map[string]any{"role": "assistant", "content": ""}
		}
		emit(done)
		_ = s.st.LogRequest(store.RequestLog{Platform: p.Platform(), KeyID: p.KeyID(), ModelID: req.Model, Status: statusOf(err, r), LatencyMS: time.Since(start).Milliseconds()})
		return
	}
	emit(map[string]any{"error": zhErrorText("all providers failed")})
}
