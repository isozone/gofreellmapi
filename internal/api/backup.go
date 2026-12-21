package api

import (
	"net/http"
)

// POST /api/backups — snapshot the live DB.
func (s *Server) backupCreate(w http.ResponseWriter, r *http.Request) {
	bi, err := s.st.BackupNow()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, bi)
}

// GET /api/backups — list snapshots.
func (s *Server) backupList(w http.ResponseWriter, r *http.Request) {
	list, err := s.st.ListBackups()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"backups": list})
}

// DELETE /api/backups/{name}
func (s *Server) backupDelete(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if err := s.st.DeleteBackup(name); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
