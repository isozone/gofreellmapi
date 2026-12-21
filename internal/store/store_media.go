package store

import (
	"crypto/rand"
	"database/sql"
)

type MediaModel struct {
	Platform, ModelID, DisplayName, Modality string
	Priority                                 int
	Enabled                                  bool
}

// ListEnabledMedia returns media_models rows for a modality (image/audio/video/
// transcription/search/decision), ordered by priority.
func (s *Store) ListEnabledMedia(modality string) ([]MediaModel, error) {
	rows, err := s.DB.Query(`SELECT platform,model_id,display_name,modality,priority,enabled
		FROM media_models WHERE modality=? AND enabled=1 ORDER BY priority,id`, modality)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MediaModel{}
	for rows.Next() {
		var m MediaModel
		var en int
		if err := rows.Scan(&m.Platform, &m.ModelID, &m.DisplayName, &m.Modality, &m.Priority, &en); err != nil {
			return nil, err
		}
		m.Enabled = en == 1
		out = append(out, m)
	}
	return out, rows.Err()
}

// ListEnabledEmbeddings returns embedding_models rows for routing /v1/embeddings.
func (s *Store) ListEnabledEmbeddings() ([]MediaModel, error) {
	rows, err := s.DB.Query(`SELECT platform,model_id,display_name,'embedding',priority,enabled
		FROM embedding_models WHERE enabled=1 ORDER BY priority,id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MediaModel{}
	for rows.Next() {
		var m MediaModel
		var en int
		if err := rows.Scan(&m.Platform, &m.ModelID, &m.DisplayName, &m.Modality, &m.Priority, &en); err != nil {
			return nil, err
		}
		m.Enabled = en == 1
		out = append(out, m)
	}
	return out, rows.Err()
}

type VideoJobRow struct {
	ID, CreatedAt, UpdatedAt string
	JobID, Platform, ModelID string
	UpstreamID, Status       string
	ResultURL, Error         string
	RequestJSON              string
}

func NewJobID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return "vid_" + hexEncode(b)
}

func hexEncode(b []byte) string {
	const d = "0123456789abcdef"
	out := make([]byte, len(b)*2)
	for i, c := range b {
		out[i*2] = d[c>>4]
		out[i*2+1] = d[c&15]
	}
	return string(out)
}

func (s *Store) CreateVideoJob(jobID, platform, modelID, upstreamID, status, reqJSON string) error {
	_, err := s.DB.Exec(`INSERT INTO video_jobs(job_id,platform,model_id,upstream_id,status,request_json,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?)`, jobID, platform, modelID, upstreamID, status, reqJSON, now(), now())
	return err
}

func (s *Store) GetVideoJob(jobID string) (VideoJobRow, bool, error) {
	var v VideoJobRow
	err := s.DB.QueryRow(`SELECT id,job_id,platform,model_id,upstream_id,status,COALESCE(result_url,''),COALESCE(error,''),COALESCE(request_json,''),created_at,updated_at
		FROM video_jobs WHERE job_id=?`, jobID).Scan(&v.ID, &v.JobID, &v.Platform, &v.ModelID, &v.UpstreamID,
		&v.Status, &v.ResultURL, &v.Error, &v.RequestJSON, &v.CreatedAt, &v.UpdatedAt)
	if err == sql.ErrNoRows {
		return v, false, nil
	}
	if err != nil {
		return v, false, err
	}
	return v, true, nil
}

func (s *Store) UpdateVideoJob(jobID, status, upstreamID, resultURL, errMsg string) error {
	if upstreamID != "" {
		if _, err := s.DB.Exec(`UPDATE video_jobs SET status=?, upstream_id=?, result_url=?, error=?, updated_at=? WHERE job_id=?`,
			status, upstreamID, resultURL, errMsg, now(), jobID); err != nil {
			return err
		}
		return nil
	}
	_, err := s.DB.Exec(`UPDATE video_jobs SET status=?, result_url=?, error=?, updated_at=? WHERE job_id=?`,
		status, resultURL, errMsg, now(), jobID)
	return err
}

// --- media/embedding admin (dashboard) ---

type MediaAdminRow struct {
	ID, Priority                                                 int64
	Platform, ModelID, DisplayName, Modality, QuotaLabel, Source string
	Enabled                                                      bool
}

func (s *Store) ListMediaAdmin(modality string) ([]MediaAdminRow, error) {
	rows, err := s.DB.Query(`SELECT id,platform,model_id,display_name,modality,COALESCE(quota_label,''),priority,enabled,source
		FROM media_models WHERE modality=? ORDER BY priority,id`, modality)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MediaAdminRow{}
	for rows.Next() {
		var r MediaAdminRow
		var en int
		if err := rows.Scan(&r.ID, &r.Platform, &r.ModelID, &r.DisplayName, &r.Modality, &r.QuotaLabel, &r.Priority, &en, &r.Source); err != nil {
			return nil, err
		}
		r.Enabled = en == 1
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) AddUserMedia(platform, modelID, displayName, modality, quotaLabel string) (int64, error) {
	if displayName == "" {
		displayName = modelID
	}
	r, err := s.DB.Exec(`INSERT INTO media_models(platform,model_id,display_name,modality,quota_label,source)
		VALUES(?,?,?,?,?,'user') ON CONFLICT(platform,model_id,modality) DO UPDATE SET display_name=excluded.display_name`,
		platform, modelID, displayName, modality, quotaLabel)
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}

func (s *Store) SetMediaEnabled(id int64, enabled bool) error {
	_, err := s.DB.Exec(`UPDATE media_models SET enabled=? WHERE id=?`, b2i(enabled), id)
	return err
}

func (s *Store) DeleteMedia(id int64) error {
	var platform, modelID, modality, source string
	err := s.DB.QueryRow(`SELECT platform,model_id,modality,source FROM media_models WHERE id=?`, id).Scan(&platform, &modelID, &modality, &source)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err := s.DB.Exec(`DELETE FROM media_models WHERE id=?`, id); err != nil {
		return err
	}
	if source == "catalog" {
		return s.AddTombstone("media", platform, modelID)
	}
	return nil
}

type EmbedAdminRow struct {
	ID, Dimensions, Priority                                   int64
	Family, Platform, ModelID, DisplayName, QuotaLabel, Source string
	Enabled                                                    bool
}

func (s *Store) ListEmbeddingsAdmin() ([]EmbedAdminRow, error) {
	rows, err := s.DB.Query(`SELECT id,family,platform,model_id,display_name,dimensions,priority,enabled,COALESCE(quota_label,''),source
		FROM embedding_models ORDER BY priority,id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []EmbedAdminRow{}
	for rows.Next() {
		var r EmbedAdminRow
		var en int
		if err := rows.Scan(&r.ID, &r.Family, &r.Platform, &r.ModelID, &r.DisplayName, &r.Dimensions, &r.Priority, &en, &r.QuotaLabel, &r.Source); err != nil {
			return nil, err
		}
		r.Enabled = en == 1
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) SetEmbeddingEnabled(id int64, enabled bool) error {
	_, err := s.DB.Exec(`UPDATE embedding_models SET enabled=? WHERE id=?`, b2i(enabled), id)
	return err
}
