package api

import (
	"encoding/json"
	"net/http"
	"strconv"
)

// GET /api/admin/media?modality=image|video|audio|search|decision
func (s *Server) adminMediaList(w http.ResponseWriter, r *http.Request) {
	mod := r.URL.Query().Get("modality")
	if mod == "" {
		mod = "image"
	}
	rows, err := s.st.ListMediaAdmin(mod)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"media": rows})
}

func (s *Server) adminMediaAdd(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Platform, ModelID, DisplayName, Modality, QuotaLabel string
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil || in.Platform == "" || in.ModelID == "" || in.Modality == "" {
		writeErr(w, http.StatusBadRequest, "platform, model_id and modality are required")
		return
	}
	id, err := s.st.AddUserMedia(in.Platform, in.ModelID, in.DisplayName, in.Modality, in.QuotaLabel)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.reloadNow()
	writeJSON(w, http.StatusCreated, map[string]any{"id": id})
}

func (s *Server) adminMediaToggle(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	en, ok := bodyEnabled(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "enabled is required")
		return
	}
	if err := s.st.SetMediaEnabled(id, en); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.reloadNow()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) adminMediaDelete(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err := s.st.DeleteMedia(id); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.reloadNow()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// GET /api/admin/embeddings
func (s *Server) adminEmbeddingsList(w http.ResponseWriter, r *http.Request) {
	rows, err := s.st.ListEmbeddingsAdmin()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"embeddings": rows})
}

func (s *Server) adminEmbeddingsToggle(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	en, ok := bodyEnabled(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "enabled is required")
		return
	}
	if err := s.st.SetEmbeddingEnabled(id, en); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.reloadNow()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
