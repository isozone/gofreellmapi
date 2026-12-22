package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"gofreellmapi/internal/auth"
	"gofreellmapi/internal/catalog"
	"gofreellmapi/internal/decision"
	"gofreellmapi/internal/logx"
	"gofreellmapi/internal/provider"
	"gofreellmapi/internal/router"
	"gofreellmapi/internal/search"
	"gofreellmapi/internal/store"
)

type Server struct {
	reg          *provider.Registry
	rt           *router.Router
	st           *store.Store
	sess         *auth.Sessions
	unifiedToken string
	cat          *catalog.Service
	reload       func() error
	staticDir    string
	embedded     fs.FS // embedded dashboard (single-binary release), served when staticDir is unset
	cacheOn      bool
	cacheTTL     int64
	cacheMax     int
	searchCl     *search.Client
	decCl        *decision.Client
	rateTracker  *store.RateLimitTracker
	stickyOn     bool                   // P3: sticky session routing enabled
	compressOn   bool                   // P3: prompt compression enabled
	logStore     *logx.Store            // P6: dashboard server-log stream
	loginLimit   *auth.LoginRateLimiter // 0.0.4: per-IP brute-force throttle
	metrics      *metrics               // 0.0.4: dependency-free request metrics
}

func New(reg *provider.Registry, rt *router.Router, st *store.Store, sess *auth.Sessions, unified string) *Server {
	s := &Server{reg: reg, rt: rt, st: st, sess: sess, unifiedToken: unified}
	s.rateTracker = store.NewRateLimitTracker()
	s.loginLimit = auth.NewLoginRateLimiter(5, 10*time.Minute, 15*time.Minute)
	s.metrics = newMetrics()
	return s
}

// SetRateTracker replaces the default rate tracker (used in tests).
func (s *Server) SetRateTracker(t *store.RateLimitTracker) { s.rateTracker = t }

// SetLogStore installs the server-log ring that backs GET /api/logs?mode=server.
func (s *Server) SetLogStore(l *logx.Store) { s.logStore = l }

// SetLoginRateLimiter installs the per-IP brute-force throttle for the
// credential endpoints.
func (s *Server) SetLoginRateLimiter(l *auth.LoginRateLimiter) { s.loginLimit = l }

// LoginRateLimiter returns the active login throttle (nil if unset) so the
// process can run its periodic GC.
func (s *Server) LoginRateLimiter() *auth.LoginRateLimiter { return s.loginLimit }

// SetStickyRouting enables/disables sticky session routing.
func (s *Server) SetStickyRouting(on bool) { s.stickyOn = on }

// SetPromptCompression enables/disables opt-in prompt compression.
func (s *Server) SetPromptCompression(on bool) { s.compressOn = on }

// SetCatalog attaches the catalog service, enabling /api/catalog/* and /v1/latest.
func (s *Server) SetCatalog(c *catalog.Service) { s.cat = c }

// SetReload installs the provider-rebuild hook (applies admin edits live).
func (s *Server) SetReload(f func() error) { s.reload = f }

// SetStatic serves the built SPA from dir (SPA fallback to index.html).
func (s *Server) SetStatic(dir string) {
	// Resolve to an absolute path: the serveStatic traversal guard rejects any
	// relative prefix, so a relative StaticDir (the default "web/dist") would 404
	// every request. Resolving here makes the guard work as intended.
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	s.staticDir = dir
}

// SetEmbeddedStatic serves the SPA from an embedded fs.FS (rooted at "dist").
func (s *Server) SetEmbeddedStatic(fsys fs.FS) { s.embedded = fsys }

func (s *Server) Handlers() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	// 0.0.4: dependency-free Prometheus exposition for ops dashboards.
	mux.HandleFunc("GET /metrics", s.metricsHandler)
	mux.HandleFunc("POST /api/login", s.login)
	// llmfree-aligned auth surface (drives the standalone AuthGate).
	mux.HandleFunc("GET /api/auth/status", s.authStatus)
	mux.HandleFunc("POST /api/auth/login", s.authLogin)
	mux.HandleFunc("POST /api/auth/setup", s.authSetup)
	mux.HandleFunc("POST /api/auth/forgot-password", s.authForgot)
	mux.HandleFunc("POST /api/auth/reset-password", s.authReset)
	mux.Handle("POST /api/auth/logout", s.session(s.authLogout))
	mux.Handle("GET /api/models", s.session(s.apiModels))
	mux.Handle("GET /v1/models", s.unified(s.models))
	mux.Handle("POST /v1/chat/completions", s.unified(s.chat))
	mux.Handle("POST /v1/embeddings", s.unified(s.embeddings))
	mux.Handle("POST /v1/audio/speech", s.unified(s.audioSpeech))
	mux.Handle("POST /v1/audio/transcriptions", s.unified(s.audioTranscriptions))
	mux.Handle("POST /v1/images/generations", s.unified(s.images))
	mux.Handle("POST /v1/videos", s.unified(s.videosCreate))
	mux.Handle("GET /v1/videos/{id}", s.unified(s.videosGet))
	mux.Handle("POST /v1/messages", s.unified(s.anthMessages))
	mux.Handle("POST /v1/completions", s.unified(s.completions))
	mux.Handle("POST /v1/responses", s.unified(s.responses))
	mux.Handle("POST /v1/search", s.unified(s.v1search))
	mux.Handle("POST /v1/decisions", s.unified(s.v1decisions))
	mux.Handle("POST /mcp", s.unified(s.mcp))
	// Ollama-native emulation.
	mux.Handle("GET /api/tags", s.unified(s.ollamaTags))
	mux.Handle("GET /api/version", s.unified(s.ollamaVersion))
	mux.Handle("POST /api/chat", s.unified(s.ollamaChat))
	mux.Handle("POST /api/generate", s.unified(s.ollamaChat))
	mux.Handle("GET /v1beta/models", s.unified(s.geminiDispatch))
	mux.Handle("/v1beta/models/", s.unified(s.geminiDispatch))
	if s.cat != nil {
		// The signed feed is public by design (downstream installs point here).
		mux.HandleFunc("GET /v1/latest", s.catalogLatest)
		mux.Handle("GET /api/catalog", s.session(s.catalogState))
		mux.Handle("GET /api/catalog/sources", s.session(s.catalogSourcesList))
		mux.Handle("POST /api/catalog/sources", s.session(s.catalogSourceAdd))
		mux.Handle("PUT /api/catalog/sources/{id}", s.session(s.catalogSourceUpdate))
		mux.Handle("DELETE /api/catalog/sources/{id}", s.session(s.catalogSourceDelete))
		mux.Handle("POST /api/catalog/sync", s.session(s.catalogSync))
		mux.Handle("GET /api/catalog/overview", s.session(s.catalogOverview))
		mux.Handle("POST /api/catalog/tombstones/clear", s.session(s.catalogTombstoneClear))
	}
	// Operations surface (session-guarded).
	mux.Handle("GET /api/stats", s.session(s.stats))
	mux.Handle("GET /api/analytics", s.session(s.analytics))
	mux.Handle("GET /api/logs", s.session(s.logs))
	mux.Handle("DELETE /api/logs", s.session(s.clearServerLogs))
	mux.Handle("GET /api/health", s.session(s.healthKeys))
	mux.Handle("POST /api/health/check-all", s.session(s.healthCheckAll))
	mux.Handle("POST /api/keys/{id}/checkin", s.session(s.keyCheckin))
	mux.Handle("GET /api/quota-signals", s.session(s.quotaSignals))
	mux.Handle("GET /api/platforms", s.session(s.platformsList))
	mux.Handle("GET /api/providers", s.session(s.providersList))
	mux.Handle("POST /api/providers", s.session(s.providerAdd))
	mux.Handle("DELETE /api/providers/{id}", s.session(s.providerDelete))
	mux.Handle("POST /api/providers/{id}/enabled", s.session(s.providerToggle))
	mux.Handle("GET /api/keys", s.session(s.keysList))
	mux.Handle("GET /api/keys/export", s.session(s.keysExport))
	mux.Handle("POST /api/keys/import", s.session(s.keysImport))
	mux.Handle("POST /api/keys", s.session(s.keyAdd))
	mux.Handle("PATCH /api/keys/{id}", s.session(s.keyPatch))
	mux.Handle("GET /api/keys/{id}/reveal", s.session(s.keyReveal))
	mux.Handle("DELETE /api/keys/{id}", s.session(s.keyDelete))
	mux.Handle("POST /api/keys/{id}/enabled", s.session(s.keyToggle))
	mux.Handle("GET /api/admin/models", s.session(s.adminModelsList))
	mux.Handle("POST /api/admin/models", s.session(s.adminModelAdd))
	mux.Handle("POST /api/admin/models/{id}/enabled", s.session(s.adminModelToggle))
	mux.Handle("DELETE /api/admin/models/{id}", s.session(s.adminModelDelete))
	mux.Handle("POST /api/models/discover", s.session(s.discoverModels))
	mux.Handle("POST /api/models/discovered", s.session(s.registerDiscovered))
	mux.Handle("POST /api/models/{id}/test", s.session(s.testModel))
	mux.Handle("POST /api/models/{id}/retire", s.session(s.retireModel))
	mux.Handle("POST /api/models/{id}/unretire", s.session(s.unretireModel))
	mux.Handle("GET /api/admin/media", s.session(s.adminMediaList))
	mux.Handle("POST /api/admin/media", s.session(s.adminMediaAdd))
	mux.Handle("POST /api/admin/media/{id}/enabled", s.session(s.adminMediaToggle))
	mux.Handle("DELETE /api/admin/media/{id}", s.session(s.adminMediaDelete))
	mux.Handle("GET /api/admin/embeddings", s.session(s.adminEmbeddingsList))
	mux.Handle("POST /api/admin/embeddings/{id}/enabled", s.session(s.adminEmbeddingsToggle))
	mux.Handle("POST /api/reload", s.session(s.reloadProviders))
	mux.Handle("GET /api/cache/stats", s.session(s.cacheStats))
	mux.Handle("DELETE /api/cache", s.session(s.cachePurge))
	mux.Handle("GET /api/settings", s.session(s.settingsGet))
	mux.Handle("GET /api/settings/api-key", s.session(s.apiKeyGet))
	mux.Handle("GET /api/settings/fusion", s.session(s.fusionSettingsGet))
	mux.Handle("PUT /api/settings/fusion", s.session(s.fusionSettingsPut))
	mux.Handle("POST /api/settings/api-key/regenerate", s.session(s.apiKeyRegenerate))
	mux.Handle("POST /api/settings", s.session(s.settingsSet))
	mux.Handle("POST /api/backups", s.session(s.backupCreate))
	mux.Handle("GET /api/backups", s.session(s.backupList))
	mux.Handle("DELETE /api/backups/{name}", s.session(s.backupDelete))
	mux.Handle("POST /api/config", s.session(s.configApply))
	mux.Handle("GET /api/fallback", s.session(s.fallbackList))
	mux.Handle("PUT /api/fallback", s.session(s.fallbackSave))
	mux.Handle("GET /api/profiles", s.session(s.profilesList))
	mux.Handle("POST /api/profiles", s.session(s.profileCreate))
	mux.Handle("PUT /api/profiles/{id}", s.session(s.profileUpdate))
	mux.Handle("DELETE /api/profiles/{id}", s.session(s.profileDelete))
	mux.Handle("GET /api/profiles/{id}/models", s.session(s.profileModelsGet))
	mux.Handle("PUT /api/profiles/{id}/models", s.session(s.profileModelsSet))
	if s.staticDir != "" || s.embedded != nil {
		mux.HandleFunc("/", s.serveStatic)
	}
	// s.observe adds X-Request-ID propagation + request metrics around every
	// handler; it is a no-op if metrics were disabled.
	return s.observe(mux)
}

func (s *Server) reloadNow() {
	if s.reload != nil {
		if err := s.reload(); err != nil {
			log.Println("provider reload:", err)
		}
	}
}

// unified guards the data-plane with the single bearer token.
func (s *Server) unified(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.unifiedToken != "" && auth.APIKey(r) != s.unifiedToken {
			writeErr(w, http.StatusUnauthorized, "invalid or missing bearer token")
			return
		}
		next(w, r)
	}
}

func (s *Server) session(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		uid, ok := s.sess.Validate(auth.Bearer(r))
		if !ok {
			writeErr(w, http.StatusUnauthorized, "invalid or expired session")
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), ctxUserIDKey, uid)))
	}
}

type ctxKey int

const ctxUserIDKey ctxKey = iota

// currentUserID returns the authenticated user id from the request context.
func currentUserID(r *http.Request) int64 {
	if v, ok := r.Context().Value(ctxUserIDKey).(int64); ok {
		return v
	}
	return 0
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "providers": s.reg.Count(), "ts": time.Now().Unix()})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var body struct{ Email, Password string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	id, hash, ok, err := s.st.GetUserByEmail(body.Email)
	if err != nil || !ok || !auth.VerifyPassword(hash, body.Password) {
		writeErr(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	tok, exp := s.sess.Create(id)
	writeJSON(w, http.StatusOK, map[string]any{"token": tok, "expires_at": exp.Unix()})
}

func (s *Server) apiModels(w http.ResponseWriter, _ *http.Request) {
	ms, err := s.st.ListEnabledModels()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]map[string]any, 0, len(ms))
	for _, m := range ms {
		out = append(out, map[string]any{"platform": m.Platform, "model_id": m.ModelID, "display_name": m.DisplayName, "enabled": true})
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": out})
}

func (s *Server) models(w http.ResponseWriter, _ *http.Request) {
	ids := append([]string{"auto", "fusion"}, s.reg.Models()...)
	out := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		out = append(out, map[string]any{"id": id, "object": "model", "owned_by": "gofreellmapi"})
	}
	writeJSON(w, http.StatusOK, map[string]any{"object": "list", "data": out})
}

func (s *Server) chat(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	var req provider.ChatRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	// P3: sticky session — extract session ID from X-Session-Id header.
	sessionID := r.Header.Get("X-Session-Id")
	// P3: opt-in prompt compression — ask a cheap model to condense the
	// conversation before routing to the target model. Only kicks in when the
	// client sets x-prompt-compress: 1 and the server has compression enabled.
	if s.compressOn && r.Header.Get("x-prompt-compress") == "1" && len(req.Messages) > 2 {
		if compressed, ok := s.maybeCompressPrompt(r.Context(), &req); ok {
			req.Messages = compressed
		}
	}
	if req.Model == "fusion" {
		var fc FusionConfig
		if len(req.Fusion) > 0 {
			if err := json.Unmarshal(req.Fusion, &fc); err != nil {
				writeErr(w, http.StatusBadRequest, "融合配置 JSON 解析失败")
				return
			}
		}
		if req.Stream {
			sctx, scancel := s.rt.WithRetryBudget(r.Context())
			defer scancel()
			s.runFusionStream(sctx, w, &req, fc)
			return
		}
		ctx, cancel := s.rt.WithRetryBudget(r.Context())
		defer cancel()
		out, ferr := s.runFusion(ctx, &req, fc)
		if ferr != nil {
			if out != nil {
				writeJSON(w, http.StatusBadGateway, map[string]any{"error": map[string]any{"message": zhErrorText(ferr.Error()), "type": "invalid_request_error"}, "x_fusion": out["x_fusion"]})
			} else {
				writeErr(w, http.StatusBadGateway, ferr.Error())
			}
			return
		}
		w.Header().Set("X-Routed-Via", "fusion")
		writeJSON(w, http.StatusOK, out)
		return
	}
	pick := func(ctx context.Context) []provider.Provider {
		return s.rt.PickForSessionCtx(ctx, req.Model, sessionID)
	}
	if req.Stream {
		candidates := pick(r.Context())
		if len(candidates) == 0 {
			writeErr(w, http.StatusServiceUnavailable, "no providers available for model (all benched or unknown)")
			return
		}
		s.stream(r.Context(), w, candidates, &req, sessionID)
		return
	}
	s.cached(w, "chat", raw, func(ww http.ResponseWriter) {
		candidates := pick(r.Context())
		if len(candidates) == 0 {
			writeErr(ww, http.StatusServiceUnavailable, "no providers available for model (all benched or unknown)")
			return
		}
		ctx, cancel := s.rt.WithRetryBudget(r.Context())
		defer cancel()
		s.nonStream(ctx, ww, candidates, &req, sessionID)
	})
}

// maybeCompressPrompt uses a cheap model from the registry to condense the
// conversation in req into a shorter set of messages. Returns the compressed
// messages on success; ok=false means compression was skipped (no available
// cheap model, request failed, or the result was not shorter). The original
// system prompt is preserved; the middle of the conversation is what gets
// compressed.
func (s *Server) maybeCompressPrompt(ctx context.Context, req *provider.ChatRequest) ([]provider.ChatMessage, bool) {
	// Pick the first available provider for the cheap compress model. We use
	// "auto" resolution so it lands on whatever the router considers best
	// for a low-cost job (typically a smaller / cheaper model).
	cands := s.rt.Pick("compress")
	if len(cands) == 0 {
		return nil, false
	}
	p := cands[0]
	// Build a compress instruction: ask the model to summarise the user/
	// assistant turns while preserving intent and constraints.
	var sb strings.Builder
	sb.WriteString("You are a prompt-compression assistant. Given the conversation below, produce a concise rewritten version that preserves the user's intent, all constraints, and key facts. Keep the system message role intact but shorten it. Output ONLY the JSON array of messages, each object having a 'role' and 'content' key. No commentary outside the JSON.\n\nConversation:\n")
	for i, m := range req.Messages {
		sb.WriteString(fmt.Sprintf("[%d] %s: %s\n", i, m.Role, m.Content))
	}
	sb.WriteString("\nNow output the compressed JSON array:")
	hrCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	resp, err := p.Chat(hrCtx, &provider.ChatRequest{
		Model:    p.ModelID(),
		Messages: []provider.ChatMessage{{Role: "user", Content: sb.String()}},
	})
	if err != nil || resp == nil || len(resp.Choices) == 0 {
		return nil, false
	}
	rawAny := resp.Choices[0].Message.Content
	var raw string
	switch v := rawAny.(type) {
	case string:
		raw = v
	default:
		// content might be a []any of {text: ...} blocks; extract first text.
		if blocks, ok := rawAny.([]any); ok && len(blocks) > 0 {
			if b, ok := blocks[0].(map[string]any); ok {
				raw, _ = b["text"].(string)
			}
		}
		if raw == "" {
			return nil, false
		}
	}
	// The model may wrap JSON in backticks — strip them.
	raw = strings.TrimPrefix(strings.TrimSpace(raw), "```")
	raw = strings.TrimSuffix(raw, "```")
	raw = strings.TrimSpace(raw)
	var compressed []provider.ChatMessage
	if err := json.Unmarshal([]byte(raw), &compressed); err != nil {
		return nil, false
	}
	// Sanity: only accept if it actually shrank and has at least 1 message.
	if len(compressed) == 0 || len(compressed) >= len(req.Messages) {
		return nil, false
	}
	// Restore the original system message — the compress model is not a
	// reliable proxy for the caller's system prompt, so we keep the client's.
	if len(req.Messages) > 0 && req.Messages[0].Role == "system" {
		compressed[0] = req.Messages[0]
	}
	return compressed, true
}

// bindSticky records the session's last successful platform so subsequent
// requests with the same X-Session-Id are pinned to that upstream.
func (s *Server) bindSticky(sessionID string, p provider.Provider) {
	if s.stickyOn && sessionID != "" {
		s.rt.BindSticky(sessionID, p.Platform())
	}
}

// recordRate updates the in-memory per-key RPM/RPD/TPM/TPD counters and the
// persistent request log after a successful completion.
func (s *Server) recordRate(p provider.Provider, totalTokens int) {
	if s.rateTracker != nil && p.KeyID() > 0 {
		s.rateTracker.RecordRequest(p.KeyID(), totalTokens)
	}
}

// withModel returns a copy of req bound to a concrete upstream model id, so
// routing "auto" (or "") sends the selected provider's real model, not the
// literal "auto" token that upstreams reject with model_not_found.
func withModel(req *provider.ChatRequest, model string) *provider.ChatRequest {
	if req.Model == model {
		return req
	}
	c := *req
	c.Model = model
	return &c
}

func (s *Server) nonStream(ctx context.Context, w http.ResponseWriter, cands []provider.Provider, req *provider.ChatRequest, sessionID string) {
	start := time.Now()
	var lastErr string
	for _, p := range cands {
		if ctx.Err() != nil {
			break
		}
		// P3: pre-flight rate check — skip keys that are over their RPM/TPM limits.
		if s.rateTracker != nil && p.KeyID() > 0 {
			rpm, tpm := s.keyRateLimits(p.KeyID())
			if s.rateTracker.OverRPM(p.KeyID(), rpm) || s.rateTracker.OverTPM(p.KeyID(), tpm) {
				continue
			}
		}
		// Bound EACH attempt to the first-byte budget (or whatever remains of the
		// retry budget), so one hanging upstream cannot consume the whole budget and
		// block failover to the next provider (fixes `auto` failing on a dead top rank).
		attempt := s.rt.AttemptBudget()
		if dl, ok := ctx.Deadline(); ok {
			if rem := time.Until(dl); rem < attempt {
				attempt = rem
			}
		}
		if attempt <= 0 {
			break
		}
		actx, acancel := context.WithTimeout(ctx, attempt)
		resp, err := p.Chat(actx, withModel(req, p.ModelID()))
		acancel()
		if err != nil {
			lastErr = err.Error()
			s.rt.Bench(p.Platform(), 15*time.Second)
			if s.logStore != nil {
				s.logStore.Append(logx.Entry{Level: "warn", Source: "routing", Provider: p.Platform(), Model: req.Model, Message: "provider bench: " + truncate(lastErr, 200)})
			}
			continue
		}
		totalTokens := 0
		if resp.Usage != nil {
			totalTokens = resp.Usage.PromptTokens + resp.Usage.CompletionTokens
		}
		s.recordRate(p, totalTokens)
		s.bindSticky(sessionID, p)
		w.Header().Set("X-Routed-Via", p.Platform()+"/"+p.ModelID())
		writeJSON(w, http.StatusOK, resp)
		rec := store.RequestLog{Platform: p.Platform(), KeyID: p.KeyID(), ModelID: p.ModelID(), Status: "ok", LatencyMS: time.Since(start).Milliseconds()}
		if resp.Usage != nil {
			rec.Input = resp.Usage.PromptTokens
			rec.Output = resp.Usage.CompletionTokens
		}
		_ = s.st.LogRequest(rec)
		return
	}
	writeErr(w, http.StatusBadGateway, "all providers failed: "+lastErr)
	_ = s.st.LogRequest(store.RequestLog{ModelID: req.Model, Status: "error", Error: lastErr, LatencyMS: time.Since(start).Milliseconds()})
}

// keyRateLimits returns the per-key RPM/TPM limits configured in api_keys.
// A value of 0 means unlimited. Used on the hot path to skip over-limit keys.
func (s *Server) keyRateLimits(keyID int64) (rpm, tpm int) {
	rpm, _, tpm, _, _ = s.st.KeyRateLimits(keyID)
	return
}

func (s *Server) stream(ctx context.Context, w http.ResponseWriter, cands []provider.Provider, req *provider.ChatRequest, sessionID string) {
	start := time.Now()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)
	kbCtx, kbCancel := context.WithCancel(ctx)
	defer kbCancel()
	go func() {
		t := time.NewTicker(10 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-kbCtx.Done():
				return
			case <-t.C:
				_, _ = w.Write([]byte(": keepalive\n\n"))
				if flusher != nil {
					flusher.Flush()
				}
			}
		}
	}()
	const (
		streamIdle = 45 * time.Second // no chunk after first byte -> treat as stalled
		streamMax  = 5 * time.Minute  // absolute per-attempt ceiling
	)
	for _, p := range cands {
		if ctx.Err() != nil {
			break
		}
		// P3: pre-flight rate check — skip keys that are over their RPM/TPM limits.
		if s.rateTracker != nil && p.KeyID() > 0 {
			rpm, tpm := s.keyRateLimits(p.KeyID())
			if s.rateTracker.OverRPM(p.KeyID(), rpm) || s.rateTracker.OverTPM(p.KeyID(), tpm) {
				continue
			}
		}
		attemptCtx, aCancel := context.WithCancel(ctx)
		gotByte := false
		fb := make(chan struct{})
		streaming := make(chan struct{}, 1)
		// First-byte watchdog: abandon a provider that never starts, so we can fail over.
		go func() {
			select {
			case <-time.After(s.rt.FirstByteBudget()):
				if !gotByte {
					aCancel()
				}
			case <-fb:
			}
		}()
		// Once streaming, guard against mid-stream stalls + an absolute cap (NOT the
		// short retry budget, which previously truncated long answers at ~20s).
		go func() {
			maxT := time.NewTimer(streamMax)
			defer maxT.Stop()
			idle := time.NewTimer(streamIdle)
			defer idle.Stop()
			for {
				select {
				case <-attemptCtx.Done():
					return
				case <-maxT.C:
					aCancel()
					return
				case <-fb:
					for {
						select {
						case <-attemptCtx.Done():
							return
						case <-maxT.C:
							aCancel()
							return
						case <-idle.C:
							aCancel()
							return
						case <-streaming:
							if !idle.Stop() {
								select {
								case <-idle.C:
								default:
								}
							}
							idle.Reset(streamIdle)
						}
					}
				}
			}
		}()
		err := p.Stream(attemptCtx, withModel(req, p.ModelID()), func(data string) error {
			if !gotByte {
				gotByte = true
				close(fb)
				kbCancel()
			}
			select {
			case streaming <- struct{}{}:
			default:
			}
			_, _ = w.Write([]byte("data: " + data + "\n\n"))
			if flusher != nil {
				flusher.Flush()
			}
			return attemptCtx.Err()
		})
		aCancel()
		if gotByte {
			_, _ = w.Write([]byte("data: [DONE]\n\n"))
			if flusher != nil {
				flusher.Flush()
			}
			st := "ok"
			recErr := ""
			if err != nil && ctx.Err() == nil {
				st = "error"
				recErr = err.Error()
				writeSSErr(w, flusher, recErr)
			}
			// P3: sticky bind for the session to the successful platform.
			s.bindSticky(sessionID, p)
			_ = s.st.LogRequest(store.RequestLog{Platform: p.Platform(), KeyID: p.KeyID(), ModelID: p.ModelID(), Status: st, Error: recErr, LatencyMS: time.Since(start).Milliseconds()})
			return
		}
		close(fb)
		s.rt.Bench(p.Platform(), 15*time.Second)
	}
	writeSSErr(w, flusher, "no provider produced a first byte within budget")
	_ = s.st.LogRequest(store.RequestLog{ModelID: req.Model, Status: "error", Error: "no first byte within budget", LatencyMS: time.Since(start).Milliseconds()})
}

// truncate caps a log message for the dashboard ring.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

func writeSSErr(w http.ResponseWriter, f http.Flusher, msg string) {
	b, _ := json.Marshal(map[string]any{"error": map[string]any{"message": msg, "type": "server_error"}})
	_, _ = w.Write([]byte("data: " + string(b) + "\n\n"))
	_, _ = w.Write([]byte("data: [DONE]\n\n"))
	if f != nil {
		f.Flush()
	}
}
func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]any{"error": map[string]any{"message": zhErrorText(msg), "type": "invalid_request_error"}})
}
