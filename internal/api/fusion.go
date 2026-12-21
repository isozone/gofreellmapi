package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"gofreellmapi/internal/provider"
)

// FusionConfig controls the virtual `fusion` model. It is accepted in the
// OpenAI chat request body and can be persisted as dashboard defaults.
type FusionConfig struct {
	Mode        string   `json:"mode"`
	Models      []string `json:"models"`
	Judge       string   `json:"judge,omitempty"`
	K           int      `json:"k"`
	Strategy    string   `json:"strategy"`
	ExposePanel bool     `json:"expose_panel"`
}

func defaultFusionConfig() FusionConfig {
	return FusionConfig{Mode: "auto", Models: []string{}, K: 4, Strategy: "synthesize", ExposePanel: false}
}

type fusionAnswer struct {
	Platform string `json:"platform"`
	Model    string `json:"model"`
	Status   string `json:"status"`
	Content  string `json:"content,omitempty"`
	Error    string `json:"error,omitempty"`
}

type fusionProviderResult struct {
	answer    fusionAnswer
	response  *provider.ChatResponse
	latencyMS int64
}

// fusionPanel selects + runs the parallel panel and returns survivors + trace.
func (s *Server) fusionPanel(ctx context.Context, req *provider.ChatRequest, inline FusionConfig) (FusionConfig, []fusionProviderResult, []fusionAnswer, int, int, error) {
	cfg, err := s.fusionConfig(inline)
	if err != nil {
		return cfg, nil, nil, 0, 0, err
	}
	var candidates []provider.Provider
	if cfg.Mode == "explicit" && len(cfg.Models) > 0 {
		seen := map[string]bool{}
		for _, id := range cfg.Models {
			if seen[id] {
				continue
			}
			seen[id] = true
			if ps := s.rt.Pick(id); len(ps) > 0 {
				candidates = append(candidates, ps[0])
			}
			if len(candidates) >= cfg.K {
				break
			}
		}
	} else {
		seen := map[string]bool{}
		for _, p := range s.rt.Pick("auto") {
			if seen[p.ModelID()] {
				continue
			}
			seen[p.ModelID()] = true
			candidates = append(candidates, p)
			if len(candidates) >= cfg.K*2 {
				break
			}
		}
	}
	if len(candidates) == 0 {
		return cfg, nil, nil, 0, 0, fmt.Errorf("融合面板没有可用模型，请先在回退链中启用模型或显式选择")
	}

	dispatch := func(batch []provider.Provider) []fusionProviderResult {
		results := make([]fusionProviderResult, len(batch))
		var wg sync.WaitGroup
		for i, p := range batch {
			wg.Add(1)
			go func(i int, p provider.Provider) {
				defer wg.Done()
				start := time.Now()
				attempt, cancel := context.WithTimeout(ctx, s.rt.FirstByteBudget())
				defer cancel()
				cr := *req
				cr.Model = p.ModelID()
				cr.Stream = false // panel slots are always gathered buffered
				resp, e := p.Chat(attempt, &cr)
				r := fusionProviderResult{answer: fusionAnswer{Platform: p.Platform(), Model: p.ModelID(), Status: "failed"}, latencyMS: time.Since(start).Milliseconds()}
				if e != nil {
					r.answer.Error = e.Error()
				} else {
					r.response = resp
					r.answer.Status = "ok"
					if len(resp.Choices) > 0 {
						if text, ok := resp.Choices[0].Message.Content.(string); ok {
							r.answer.Content = strings.TrimSpace(text)
						}
					}
					if r.answer.Content == "" && len(resp.Choices) == 0 {
						r.answer.Status = "failed"
						r.answer.Error = "上游返回空响应"
					}
				}
				results[i] = r
			}(i, p)
		}
		wg.Wait()
		return results
	}

	target := cfg.K
	if len(candidates) < target {
		target = len(candidates)
	}
	results := dispatch(candidates[:target])
	countOK := func() int {
		n := 0
		for _, r := range results {
			if r.answer.Status == "ok" && r.answer.Content != "" {
				n++
			}
		}
		return n
	}
	if cfg.Mode == "auto" {
		for cursor := target; cursor < len(candidates) && countOK() < target; {
			need := target - countOK()
			next := cursor + need
			if next > len(candidates) {
				next = len(candidates)
			}
			results = append(results, dispatch(candidates[cursor:next])...)
			cursor = next
		}
	}

	var survivors []fusionProviderResult
	panel := make([]fusionAnswer, 0, len(results))
	totalIn, totalOut := 0, 0
	for _, r := range results {
		panel = append(panel, r.answer)
		if r.response != nil && r.response.Usage != nil {
			totalIn += r.response.Usage.PromptTokens
			totalOut += r.response.Usage.CompletionTokens
		}
		if r.answer.Status == "ok" && r.answer.Content != "" {
			survivors = append(survivors, r)
		}
	}
	if len(survivors) == 0 {
		parts := []string{}
		for _, a := range panel {
			parts = append(parts, a.Platform+"/"+a.Model+": "+a.Error)
		}
		return cfg, survivors, panel, totalIn, totalOut, fmt.Errorf("融合面板全部失败：%s", strings.Join(parts, "; "))
	}
	return cfg, survivors, panel, totalIn, totalOut, nil
}

func pickWinner(survivors []fusionProviderResult) fusionProviderResult {
	w := survivors[0]
	for _, r := range survivors[1:] {
		if len([]rune(r.answer.Content)) > len([]rune(w.answer.Content)) {
			w = r
		}
	}
	return w
}

func judgeMessages(req *provider.ChatRequest, survivors []fusionProviderResult) *provider.ChatRequest {
	var blocks []string
	for i, r := range survivors {
		blocks = append(blocks, fmt.Sprintf("--- 回答 %d (%s/%s) ---\n%s", i+1, r.answer.Platform, r.answer.Model, r.answer.Content))
	}
	return &provider.ChatRequest{
		Model: "auto",
		Messages: []provider.ChatMessage{
			{Role: "system", Content: "你是融合评审。请综合以下独立回答，取各家之长，直接输出一个完整、自洽的最终答案。不要提到这些候选回答或评审过程。"},
			{Role: "user", Content: "请回答用户最初的问题。以下是各模型给出的候选回答：\n\n" + strings.Join(blocks, "\n\n")},
		},
	}
}

func (s *Server) runFusion(ctx context.Context, req *provider.ChatRequest, inline FusionConfig) (map[string]any, error) {
	cfg, survivors, panel, totalIn, totalOut, err := s.fusionPanel(ctx, req, inline)
	if err != nil {
		out := map[string]any{}
		if panel != nil {
			out["x_fusion"] = map[string]any{"strategy": cfg.Strategy, "synthesized": false, "panel": panel}
		}
		return out, err
	}
	finalText := ""
	judgeLabel := ""
	synthesized := false
	winner := pickWinner(survivors)
	if cfg.Strategy != "best_of" && len(survivors) >= 2 {
		judgeReq := judgeMessages(req, survivors)
		judge := s.rt.Pick(cfg.Judge)
		if len(judge) == 0 {
			judge = s.rt.Pick("auto")
		}
		for _, p := range judge {
			if ctx.Err() != nil {
				break
			}
			attempt, cancel := context.WithTimeout(ctx, s.rt.FirstByteBudget())
			cr := *judgeReq
			cr.Model = p.ModelID()
			resp, e := p.Chat(attempt, &cr)
			cancel()
			if e != nil || len(resp.Choices) == 0 {
				continue
			}
			text, _ := resp.Choices[0].Message.Content.(string)
			if strings.TrimSpace(text) == "" {
				continue
			}
			finalText = strings.TrimSpace(text)
			judgeLabel = p.Platform() + "/" + p.ModelID()
			synthesized = true
			if resp.Usage != nil {
				totalIn += resp.Usage.PromptTokens
				totalOut += resp.Usage.CompletionTokens
			}
			break
		}
	}
	if finalText == "" {
		finalText = winner.answer.Content
	}
	response := map[string]any{
		"id": fmt.Sprintf("fusion-%d", time.Now().UnixNano()), "object": "chat.completion",
		"created": time.Now().Unix(), "model": "fusion",
		"choices": []map[string]any{{"index": 0, "message": map[string]any{"role": "assistant", "content": finalText}, "finish_reason": "stop"}},
		"usage":   map[string]any{"prompt_tokens": totalIn, "completion_tokens": totalOut, "total_tokens": totalIn + totalOut},
	}
	if cfg.ExposePanel {
		response["x_fusion"] = map[string]any{"strategy": cfg.Strategy, "synthesized": synthesized, "judge": judgeLabel, "panel": panel}
	}
	return response, nil
}

// runFusionStream streams the fusion result as OpenAI SSE chunks. The panel is
// gathered (buffered), then the judge answer is streamed token-by-token; for
// best_of (or judge failure) the winning answer is emitted as a single delta.
func (s *Server) runFusionStream(ctx context.Context, w http.ResponseWriter, req *provider.ChatRequest, inline FusionConfig) {
	flusher, _ := w.(http.Flusher)
	writeChunk := func(obj map[string]any) {
		b, _ := json.Marshal(obj)
		fmt.Fprintf(w, "data: %s\n\n", b)
		if flusher != nil {
			flusher.Flush()
		}
	}
	id := fmt.Sprintf("fusion-%d", time.Now().UnixNano())
	created := time.Now().Unix()
	chunk := func(delta map[string]any, finish any) {
		writeChunk(map[string]any{"id": id, "object": "chat.completion.chunk", "created": created, "model": "fusion",
			"choices": []map[string]any{{"index": 0, "delta": delta, "finish_reason": finish}}})
	}

	cfg, survivors, panel, _, _, err := s.fusionPanel(ctx, req, inline)
	if err != nil {
		w.Header().Set("Content-Type", "text/event-stream")
		if cfg.ExposePanel && panel != nil {
			writeChunk(map[string]any{"_fusion": map[string]any{"strategy": cfg.Strategy, "synthesized": false, "panel": panel, "error": err.Error()}})
		}
		writeChunk(map[string]any{"error": map[string]any{"message": zhErrorText(err.Error())}})
		fmt.Fprint(w, "data: [DONE]\n\n")
		if flusher != nil {
			flusher.Flush()
		}
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	if cfg.ExposePanel {
		writeChunk(map[string]any{"_fusion": map[string]any{"strategy": cfg.Strategy, "panel": panel}})
	}
	chunk(map[string]any{"role": "assistant"}, nil)

	streamed := false
	if cfg.Strategy != "best_of" && len(survivors) >= 2 {
		judgeReq := judgeMessages(req, survivors)
		judge := s.rt.Pick(cfg.Judge)
		if len(judge) == 0 {
			judge = s.rt.Pick("auto")
		}
		for _, p := range judge {
			if ctx.Err() != nil {
				break
			}
			attempt, cancel := context.WithTimeout(ctx, s.rt.FirstByteBudget()+30*time.Second)
			cr := *judgeReq
			cr.Model = p.ModelID()
			got := false
			e := p.Stream(attempt, &cr, func(data string) error {
				var c map[string]any
				if json.Unmarshal([]byte(data), &c) != nil {
					return nil
				}
				if ch, ok := c["choices"].([]any); ok && len(ch) > 0 {
					if m, ok := ch[0].(map[string]any); ok {
						if d, ok := m["delta"].(map[string]any); ok {
							if tc, ok := d["content"].(string); ok && tc != "" {
								got = true
								streamed = true
								chunk(map[string]any{"content": tc}, nil)
							}
						}
					}
				}
				return attempt.Err()
			})
			cancel()
			if got && e == nil {
				break
			}
			streamed = false
		}
	}
	if !streamed {
		chunk(map[string]any{"content": pickWinner(survivors).answer.Content}, nil)
	}
	chunk(map[string]any{}, "stop")
	fmt.Fprint(w, "data: [DONE]\n\n")
	if flusher != nil {
		flusher.Flush()
	}
}

func (s *Server) fusionConfig(inline FusionConfig) (FusionConfig, error) {
	cfg := defaultFusionConfig()
	if raw, ok := s.st.GetSetting("fusion_config"); ok && raw != "" {
		if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
			return cfg, err
		}
	}
	if inline.Mode != "" {
		cfg.Mode = inline.Mode
	}
	if inline.Models != nil {
		cfg.Models = inline.Models
	}
	if inline.Judge != "" {
		cfg.Judge = inline.Judge
	}
	if inline.K > 0 {
		cfg.K = inline.K
	}
	if inline.Strategy != "" {
		cfg.Strategy = inline.Strategy
	}
	cfg.ExposePanel = cfg.ExposePanel || inline.ExposePanel
	if cfg.Mode != "auto" && cfg.Mode != "explicit" {
		return cfg, fmt.Errorf("融合模式必须是 auto 或 explicit")
	}
	if cfg.Strategy != "synthesize" && cfg.Strategy != "best_of" {
		return cfg, fmt.Errorf("融合策略必须是 synthesize 或 best_of")
	}
	if cfg.K < 1 {
		cfg.K = 1
	}
	if cfg.K > 8 {
		cfg.K = 8
	}
	return cfg, nil
}

func (s *Server) fusionSettingsGet(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.fusionConfig(FusionConfig{})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"config": cfg, "maxK": 8})
}

func (s *Server) fusionSettingsPut(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Config FusionConfig `json:"config"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	cfg, err := s.fusionConfig(in.Config)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	// Saving must replace, not merge, so cleared fields stay cleared.
	cfg.Mode = in.Config.Mode
	if cfg.Mode == "" {
		cfg.Mode = "auto"
	}
	cfg.Models = append([]string{}, in.Config.Models...)
	cfg.Judge = in.Config.Judge
	cfg.K = in.Config.K
	if cfg.K < 1 {
		cfg.K = 4
	}
	if cfg.K > 8 {
		cfg.K = 8
	}
	cfg.Strategy = in.Config.Strategy
	if cfg.Strategy == "" {
		cfg.Strategy = "synthesize"
	}
	cfg.ExposePanel = in.Config.ExposePanel
	raw, _ := json.Marshal(cfg)
	if err := s.st.SetSetting("fusion_config", string(raw)); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"config": cfg, "maxK": 8})
}

// modelIDs is shared with the Fusion page's auto-mode preview.
func (s *Server) modelIDs() []string {
	ids := s.reg.Models()
	sort.Strings(ids)
	return ids
}
