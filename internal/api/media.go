package api

import (
	"encoding/json"
	"io"
	"net/http"
	"time"

	"gofreellmapi/internal/provider"
	"gofreellmapi/internal/store"
)

// pick returns providers that can serve the request, by model id (or all) and
// filtered by a capability predicate, honouring platform cooldowns.
func (s *Server) pick(model string, ok func(provider.Provider) bool) []provider.Provider {
	var base []provider.Provider
	if model == "" || model == "auto" {
		base = s.reg.All()
	} else {
		base = s.reg.Candidates(model)
		if len(base) == 0 {
			base = s.reg.All() // model may not be keyed; let capability decide
		}
	}
	out := make([]provider.Provider, 0, len(base))
	for _, p := range base {
		if !ok(p) {
			continue
		}
		if s.rt.IsBenched(p.Platform()) {
			continue
		}
		out = append(out, p)
	}
	return out
}

// POST /v1/embeddings
func (s *Server) embeddings(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	var in struct {
		Model string          `json:"model"`
		Input json.RawMessage `json:"input"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	s.cached(w, "embeddings", raw, func(ww http.ResponseWriter) {
		input := toInputSlice(in.Input)
		cands := s.pick(in.Model, func(p provider.Provider) bool { _, o := p.(provider.Embedder); return o })
		if len(cands) == 0 {
			writeErr(ww, http.StatusServiceUnavailable, "no embedding provider available")
			return
		}
		start := time.Now()
		for _, p := range cands {
			emb, err := p.(provider.Embedder).Embeddings(r.Context(), in.Model, input)
			if err != nil {
				s.rt.Bench(p.Platform(), 15*time.Second)
				continue
			}
			ww.Header().Set("X-Routed-Via", p.Platform()+"/"+p.ModelID())
			_ = s.st.LogRequest(store.RequestLog{Platform: p.Platform(), KeyID: p.KeyID(), ModelID: in.Model, Status: "ok", LatencyMS: time.Since(start).Milliseconds()})
			writeJSON(ww, http.StatusOK, emb)
			return
		}
		_ = s.st.LogRequest(store.RequestLog{ModelID: in.Model, Status: "error", Error: "all embedding providers failed", LatencyMS: time.Since(start).Milliseconds()})
		writeErr(ww, http.StatusBadGateway, "all embedding providers failed")
	})
}

// POST /v1/images/generations
func (s *Server) images(w http.ResponseWriter, r *http.Request) {
	var in provider.ImageRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20)).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	cands := s.pick(in.Model, func(p provider.Provider) bool { _, o := p.(provider.ImageGenerator); return o })
	if len(cands) == 0 {
		writeErr(w, http.StatusServiceUnavailable, "no image provider available")
		return
	}
	start := time.Now()
	for _, p := range cands {
		resp, err := p.(provider.ImageGenerator).GenerateImage(r.Context(), &in)
		if err != nil {
			s.rt.Bench(p.Platform(), 15*time.Second)
			continue
		}
		w.Header().Set("X-Routed-Via", p.Platform()+"/"+p.ModelID())
		_ = s.st.LogRequest(store.RequestLog{Platform: p.Platform(), KeyID: p.KeyID(), ModelID: in.Model, Status: "ok", LatencyMS: time.Since(start).Milliseconds()})
		writeJSON(w, http.StatusOK, resp)
		return
	}
	_ = s.st.LogRequest(store.RequestLog{ModelID: in.Model, Status: "error", Error: "all image providers failed", LatencyMS: time.Since(start).Milliseconds()})
	writeErr(w, http.StatusBadGateway, "all image providers failed")
}

// POST /v1/videos — create an async video job.
func (s *Server) videosCreate(w http.ResponseWriter, r *http.Request) {
	var in provider.VideoRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20)).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	cands := s.pick(in.Model, func(p provider.Provider) bool { _, o := p.(provider.VideoGenerator); return o })
	if len(cands) == 0 {
		writeErr(w, http.StatusServiceUnavailable, "no video provider available")
		return
	}
	rawReq, _ := json.Marshal(in)
	for _, p := range cands {
		vg := p.(provider.VideoGenerator)
		job, err := vg.CreateVideo(r.Context(), &in)
		if err != nil {
			s.rt.Bench(p.Platform(), 15*time.Second)
			continue
		}
		gid := store.NewJobID()
		if err := s.st.CreateVideoJob(gid, p.Platform(), p.ModelID(), job.UpstreamID, job.Status, string(rawReq)); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		_ = s.st.LogRequest(store.RequestLog{Platform: p.Platform(), KeyID: p.KeyID(), ModelID: p.ModelID(), Status: "ok", Error: "video created"})
		writeJSON(w, http.StatusOK, map[string]any{
			"id": gid, "status": job.Status, "model": p.ModelID(), "created_at": job.CreatedAt,
		})
		return
	}
	writeErr(w, http.StatusBadGateway, "all video providers failed")
}

// GET /v1/videos/{id} — poll a video job (refreshes non-terminal upstream status).
func (s *Server) videosGet(w http.ResponseWriter, r *http.Request) {
	gid := r.PathValue("id")
	row, ok, err := s.st.GetVideoJob(gid)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !ok {
		writeErr(w, http.StatusNotFound, "no such job")
		return
	}
	status, url, e := row.Status, row.ResultURL, row.Error
	// Terminal rows are served from cache; otherwise poll the upstream once.
	if row.Status != "completed" && row.Status != "failed" {
		for _, p := range s.reg.Candidates(row.ModelID) {
			if p.Platform() != row.Platform {
				continue
			}
			vg, o := p.(provider.VideoGenerator)
			if !o {
				continue
			}
			j, perr := vg.PollVideo(r.Context(), row.UpstreamID)
			if perr != nil {
				break
			}
			status, url, e = j.Status, j.URL, j.Error
			_ = s.st.UpdateVideoJob(gid, status, j.UpstreamID, url, e)
			break
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id": gid, "status": status, "model": row.ModelID,
		"url": url, "error": e, "created_at": row.CreatedAt,
	})
}

// toInputSlice accepts OpenAI embeddings `input` shapes: string, [string], [int],
// [[int]]. We only forward string / [string]; token arrays are stringified.
func toInputSlice(raw json.RawMessage) []string {
	if len(raw) == 0 {
		return nil
	}
	var single string
	if err := json.Unmarshal(raw, &single); err == nil {
		return []string{single}
	}
	var arr []string
	if err := json.Unmarshal(raw, &arr); err == nil {
		return arr
	}
	var mixed []json.RawMessage
	if err := json.Unmarshal(raw, &mixed); err == nil {
		out := make([]string, 0, len(mixed))
		for _, m := range mixed {
			var st string
			if json.Unmarshal(m, &st) == nil {
				out = append(out, st)
			} else {
				out = append(out, string(m)) // numeric ids: pass raw JSON as token string
			}
		}
		return out
	}
	return []string{string(raw)}
}
