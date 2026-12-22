package store

import "gofreellmapi/internal/logx"

// --- server log persistence (logx sink) ---

// AppendServerLog persists one warn/error line. The id is authoritative (assigned
// by the logx ring); a collision on re-log just overwrites the row.
func (s *Store) AppendServerLog(e logx.Entry) (int64, error) {
	_, err := s.DB.Exec(`INSERT INTO server_logs(id,ts,level,source,provider,model,event,request_id,message) VALUES(?,?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET ts=excluded.ts, level=excluded.level, source=excluded.source,
		provider=excluded.provider, model=excluded.model, event=excluded.event, request_id=excluded.request_id,
		message=excluded.message`, e.ID, e.TS, e.Level, e.Source, e.Provider, e.Model, e.Event, e.RequestID, e.Message)
	return e.ID, err
}

// SeedServerLogID returns the highest persisted id so the ring's id sequence never
// goes backwards across a restart (a cursor held by an open tab stays valid).
func (s *Store) SeedServerLogID() (int64, error) {
	var id int64
	err := s.DB.QueryRow(`SELECT COALESCE(MAX(id),0) FROM server_logs`).Scan(&id)
	return id, err
}

// ListServerLogs returns durable warn/error rows, newest-first, above the given
// id. Used to backfill the live ring at boot so the dashboard shows the warnings
// that preceded the restart instead of an empty panel.
func (s *Store) ListServerLogs(limit int) ([]logx.Entry, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := s.DB.Query(`SELECT id,ts,level,source,provider,model,event,request_id,message FROM server_logs ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]logx.Entry, 0, limit)
	for rows.Next() {
		var e logx.Entry
		if err := rows.Scan(&e.ID, &e.TS, &e.Level, &e.Source, &e.Provider, &e.Model, &e.Event, &e.RequestID, &e.Message); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
