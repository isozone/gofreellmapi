package api

import (
	"encoding/json"
	"io"
	"net/http"
	"time"

	"gofreellmapi/internal/provider"
	"gofreellmapi/internal/store"
)

// POST /v1/audio/speech — TTS, returns raw audio.
func (s *Server) audioSpeech(w http.ResponseWriter, r *http.Request) {
	var in provider.SpeechRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20)).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	cands := s.pick(in.Model, func(p provider.Provider) bool { _, o := p.(provider.Speaker); return o })
	if len(cands) == 0 {
		writeErr(w, http.StatusServiceUnavailable, "no speech provider available")
		return
	}
	start := time.Now()
	for _, p := range cands {
		audio, ct, err := p.(provider.Speaker).Speech(r.Context(), &in)
		if err != nil {
			s.rt.Bench(p.Platform(), 15*time.Second)
			continue
		}
		w.Header().Set("Content-Type", ct)
		w.Header().Set("X-Routed-Via", p.Platform()+"/"+p.ModelID())
		_ = s.st.LogRequest(store.RequestLog{Platform: p.Platform(), KeyID: p.KeyID(), ModelID: in.Model, Status: "ok", LatencyMS: time.Since(start).Milliseconds()})
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(audio)
		return
	}
	_ = s.st.LogRequest(store.RequestLog{ModelID: in.Model, Status: "error", Error: "all speech providers failed", LatencyMS: time.Since(start).Milliseconds()})
	writeErr(w, http.StatusBadGateway, "all speech providers failed")
}

// POST /v1/audio/transcriptions — STT via multipart upload, returns {text}.
func (s *Server) audioTranscriptions(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseMultipartForm(32 << 20)
	file, hdr, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "audio file required in 'file' field")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 25<<20))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "read failed")
		return
	}
	req := &provider.TranscribeRequest{
		Model:    r.FormValue("model"),
		File:     data,
		Filename: hdr.Filename,
		Language: r.FormValue("language"),
		Prompt:   r.FormValue("prompt"),
	}
	cands := s.pick(req.Model, func(p provider.Provider) bool { _, o := p.(provider.Transcriber); return o })
	if len(cands) == 0 {
		writeErr(w, http.StatusServiceUnavailable, "no transcription provider available")
		return
	}
	start := time.Now()
	for _, p := range cands {
		resp, terr := p.(provider.Transcriber).Transcribe(r.Context(), req)
		if terr != nil {
			s.rt.Bench(p.Platform(), 15*time.Second)
			continue
		}
		w.Header().Set("X-Routed-Via", p.Platform()+"/"+p.ModelID())
		_ = s.st.LogRequest(store.RequestLog{Platform: p.Platform(), KeyID: p.KeyID(), ModelID: req.Model, Status: "ok", LatencyMS: time.Since(start).Milliseconds()})
		writeJSON(w, http.StatusOK, map[string]any{"text": resp.Text})
		return
	}
	writeErr(w, http.StatusBadGateway, "all transcription providers failed")
}
