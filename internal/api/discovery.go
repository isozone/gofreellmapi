package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"gofreellmapi/internal/provider"
	"gofreellmapi/internal/store"
)

// classifyKind heuristically tags a model id by capability, mirroring llmfree's
// discovery (chat vs embedding/audio/image). Chat is the default.
func classifyKind(id string) string {
	l := strings.ToLower(id)
	switch {
	case regexp.MustCompile(`embed|bge-|e5-|gte-|text-embedding`).MatchString(l):
		return "embedding"
	case regexp.MustCompile(`whisper|tts|speech|audio|transcri`).MatchString(l):
		return "audio"
	case regexp.MustCompile(`image|flux|sd-|stable-diff|dall|seedream`).MatchString(l):
		return "image"
	default:
		return "chat"
	}
}

// POST /api/models/discover {platform, key?, baseUrl?} -> upstream /models list.
func (s *Server) discoverModels(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Platform string `json:"platform"`
		Key      string `json:"key"`
		BaseURL  string `json:"baseUrl"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil || in.Platform == "" {
		writeErr(w, http.StatusBadRequest, "platform is required")
		return
	}
	ptBase, ptCred, _ := s.st.ProbeTarget(in.Platform)
	base, cred := ptBase, ptCred
	if in.Key != "" {
		base, cred = provider.ResolveEndpoint(in.Platform, ptBase, in.BaseURL, in.Key)
	} else if in.BaseURL != "" {
		base = in.BaseURL
	}
	base, cred = provider.ResolveEndpoint(in.Platform, base, "", cred)
	if base == "" {
		writeErr(w, http.StatusBadRequest, "no endpoint for platform (add a key or base URL)")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, base+"/models", nil)
	if cred != "" {
		req.Header.Set("Authorization", "Bearer "+cred)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"models": []any{}, "error": "probe failed: " + err.Error()})
		return
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode != http.StatusOK {
		writeJSON(w, http.StatusOK, map[string]any{"models": []any{}, "error": "upstream " + http.StatusText(resp.StatusCode)})
		return
	}
	var doc struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(raw, &doc)
	out := make([]map[string]string, 0, len(doc.Data))
	seen := map[string]bool{}
	for _, m := range doc.Data {
		if m.ID == "" || seen[m.ID] {
			continue
		}
		seen[m.ID] = true
		out = append(out, map[string]string{"id": m.ID, "kind": classifyKind(m.ID)})
	}
	// stable ordering: chat first, then alphabetical
	sortModels(out)
	writeJSON(w, http.StatusOK, map[string]any{"models": out, "count": len(out)})
}

func sortModels(m []map[string]string) {
	for i := 1; i < len(m); i++ {
		for j := i; j > 0; j-- {
			ki, kj := m[j]["kind"] == "chat", m[j-1]["kind"] == "chat"
			if (ki && !kj) || (ki == kj && m[j]["id"] < m[j-1]["id"]) {
				m[j], m[j-1] = m[j-1], m[j]
			} else {
				break
			}
		}
	}
}

// trunc safely shortens a string to n runes.
func trunc(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// POST /api/models/discovered {platform, models:[{model,kind}]} -> register rows.
func (s *Server) registerDiscovered(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Platform string                  `json:"platform"`
		Models   []store.DiscoveredModel `json:"models"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil || in.Platform == "" {
		writeErr(w, http.StatusBadRequest, "platform and models are required")
		return
	}
	if len(in.Models) > 2000 {
		writeErr(w, http.StatusBadRequest, "too many models")
		return
	}
	added, skipped, err := s.st.RegisterDiscovered(in.Platform, in.Models)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.reloadNow()
	writeJSON(w, http.StatusOK, map[string]any{"added": added, "skipped": skipped})
}

// POST /api/models/{id}/test -> live chat probe against the model's providers.
func (s *Server) testModel(w http.ResponseWriter, r *http.Request) {
	m, err := s.st.GetModelByID(idParam(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if m == nil {
		writeErr(w, http.StatusNotFound, "model not found")
		return
	}
	cands := s.rt.Pick(m.ModelID)
	if len(cands) == 0 {
		// No route: may be retired upstream already.
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": zhErrorText("no providers available (all benched, over cap, retired, or disabled)"), "retired": s.modelRetired(m)})
		return
	}
	req := &provider.ChatRequest{Model: m.ModelID, MaxTokens: 8,
		Messages: []provider.ChatMessage{{Role: "user", Content: "Reply with the single word OK."}}}
	ctx, cancel := s.rt.WithRetryBudget(r.Context())
	defer cancel()
	start := time.Now()
	var lastErr string
	for _, p := range cands {
		resp, perr := p.Chat(ctx, req)
		if perr != nil {
			lastErr = perr.Error()
			continue
		}
		reply := ""
		if len(resp.Choices) > 0 {
			if c, ok := resp.Choices[0].Message.Content.(string); ok {
				reply = strings.TrimSpace(c)
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "latencyMs": time.Since(start).Milliseconds(),
			"via": p.Platform() + "/" + p.ModelID(), "reply": trunc(reply, 40)})
		return
	}
	retired := false
	if lastErr != "" && isEOL(lastErr) {
		if _, rerr := s.st.RetireModel(m.Platform, m.ModelID, "auto-retired: "+trunc(lastErr, 60)); rerr == nil {
			s.reloadNow()
			retired = true
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": lastErr, "retired": retired, "latencyMs": time.Since(start).Milliseconds()})
}

// modelRetired reports whether a model row is currently upstream-retired.
func (s *Server) modelRetired(m *store.ModelRef) bool {
	rs, err := s.st.RetiredSet()
	if err != nil {
		return false
	}
	return rs[m.Platform+":"+m.ModelID]
}

// POST /api/models/{id}/retire {reason?} -> upstream retirement (disable + tombstone).
func (s *Server) retireModel(w http.ResponseWriter, r *http.Request) {
	m, err := s.st.GetModelByID(idParam(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if m == nil {
		writeErr(w, http.StatusNotFound, "model not found")
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&in)
	rows, err := s.st.RetireModel(m.Platform, m.ModelID, in.Reason)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.reloadNow()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "rowsOff": rows})
}

// POST /api/models/{id}/unretire -> lift an upstream retirement (re-enable).
func (s *Server) unretireModel(w http.ResponseWriter, r *http.Request) {
	m, err := s.st.GetModelByID(idParam(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if m == nil {
		writeErr(w, http.StatusNotFound, "model not found")
		return
	}
	lifted, err := s.st.LiftRetirement(m.Platform, m.ModelID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.reloadNow()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "lifted": lifted})
}

// isEOL reports whether a probe error means the model is gone upstream (410 / end-of-life).
func isEOL(errStr string) bool {
	l := strings.ToLower(errStr)
	for _, sig := range []string{" 410", "upstream 410", "end of life", "end-of-life", "no longer available", "has been retired", "model was retired", "does not exist", "unknown model", "unsupported model"} {
		if strings.Contains(l, sig) {
			return true
		}
	}
	return false
}
