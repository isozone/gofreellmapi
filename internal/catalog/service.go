package catalog

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"gofreellmapi/internal/store"
)

// Service orchestrates multi-source sync and local re-signing, making this node
// both a catalog consumer and (via Latest) a catalog producer.
type Service struct {
	st      *store.Store
	fetcher *Fetcher
	dir     string
	kp      *LocalKeypair
}

func NewService(st *store.Store, dir string) (*Service, error) {
	kp, err := EnsureLocalKeypair(dir)
	if err != nil {
		return nil, err
	}
	return &Service{st: st, fetcher: NewFetcher(), dir: dir, kp: kp}, nil
}

// PublicKeyPEM exposes the local signing key so downstream installs can trust it.
func (s *Service) PublicKeyPEM() string { return s.kp.PublicKeyPEM() }

// SyncAll fetches every enabled source, verifies each independently, applies the
// union merge, then rebuilds and re-signs the local document. Per-source errors
// are recorded but never abort the whole sync; only a total wipeout (no source
// verified) leaves the store unchanged and returns an error.
func (s *Service) SyncAll() (*MergeCounts, error) {
	srcs, err := s.st.ListCatalogSources()
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC().Format("2006-01-02 15:04:05")
	var docs []SourceDoc
	var ok int
	for _, src := range srcs {
		if src.Enabled != 1 {
			continue
		}
		raw, _, doc, ferr := s.fetcher.Fetch(src.BaseURL, src.PublicKey)
		if ferr != nil {
			_ = s.st.SetCatalogSourceResult(src.ID, src.LastVer, now, ferr.Error())
			continue
		}
		_ = s.st.SetCatalogSourceResult(src.ID, doc.Version, now, "")
		docs = append(docs, SourceDoc{SourceID: src.ID, Priority: src.Priority, Doc: doc, Raw: raw})
		ok++
	}
	if ok == 0 {
		return nil, fmt.Errorf("no catalog source verified successfully")
	}
	c, err := Merge(s.st, docs)
	if err != nil {
		return nil, err
	}
	// Rebuild + re-sign the merged state as this node's own document.
	if _, err := s.PublishLocal(); err != nil {
		return c, fmt.Errorf("merge ok but local re-sign failed: %w", err)
	}
	_ = s.st.SetSetting("catalog_applied_at", now)
	return c, nil
}

// BuildLocal reconstructs a Document from the merged DB state.
func (s *Service) BuildLocal() *Document {
	d := &Document{
		Version:     time.Now().UTC().Format("20060102-150405"),
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Tier:        "live",
		Models:      []Model{},
		Quirks:      []Quirk{},
	}
	// Chat models (all sources, enabled or not — preserve operator state).
	if rows, err := s.st.DB.Query(`SELECT platform, model_id, display_name, intelligence_rank, speed_rank,
		size_label, COALESCE(monthly_token_budget,''), context_window, rpm_limit, enabled, supports_vision, supports_tools
		FROM models ORDER BY platform, model_id`); err == nil {
		for rows.Next() {
			var m Model
			var ctx, rpm sql.NullInt64
			var en, vis, tools int
			rows.Scan(&m.Platform, &m.ModelID, &m.DisplayName, &m.IntelligenceRank, &m.SpeedRank,
				&m.SizeLabel, &m.MonthlyTokenBudget, &ctx, &rpm, &en, &vis, &tools)
			m.Enabled = en == 1
			m.Modality = "text"
			d.Models = append(d.Models, m)
		}
		rows.Close()
	}
	// Media models (image/audio/transcription/video/search/decision).
	if rows, err := s.st.DB.Query(`SELECT platform, model_id, display_name, modality, priority, enabled,
		quota_label FROM media_models ORDER BY platform, model_id, modality`); err == nil {
		for rows.Next() {
			var p, mid, dn, mod, ql string
			var pr, en int
			rows.Scan(&p, &mid, &dn, &mod, &pr, &en, &ql)
			m := Model{Platform: p, ModelID: mid, DisplayName: dn, Modality: mod, IntelligenceRank: pr, Enabled: en == 1, MediaNote: ql}
			d.Models = append(d.Models, m)
		}
		rows.Close()
	}
	// Embeddings.
	if rows, err := s.st.DB.Query(`SELECT family, platform, model_id, display_name, dimensions,
		max_input_tokens, priority, enabled, quota_label FROM embedding_models ORDER BY platform, model_id`); err == nil {
		for rows.Next() {
			var e Embedding
			var mit sql.NullInt64
			var en int
			rows.Scan(&e.Family, &e.Platform, &e.ModelID, &e.DisplayName, &e.Dimensions,
				&mit, &e.Priority, &en, &e.QuotaLabel)
			e.Enabled = en == 1
			d.Embeddings = append(d.Embeddings, e)
		}
		rows.Close()
	}
	// Quirks + targets.
	if rows, err := s.st.DB.Query(`SELECT id, slug, title, body, severity FROM quirks ORDER BY slug`); err == nil {
		for rows.Next() {
			var id int64
			var q Quirk
			rows.Scan(&id, &q.Slug, &q.Title, &q.Body, &q.Severity)
			q.Targets = []QuirkSelector{}
			if trows, terr := s.st.DB.Query(`SELECT platform, model_glob FROM quirk_targets WHERE quirk_id=?`, id); terr == nil {
				for trows.Next() {
					var pl, mg sql.NullString
					trows.Scan(&pl, &mg)
					sel := QuirkSelector{}
					if pl.Valid {
						v := pl.String
						sel.Platform = &v
					}
					if mg.Valid {
						v := mg.String
						sel.ModelGlob = &v
					}
					q.Targets = append(q.Targets, sel)
				}
				trows.Close()
			}
			d.Quirks = append(d.Quirks, q)
		}
		rows.Close()
	}
	return d
}

// PublishLocal rebuilds the merged document, re-signs it with the local key, and
// persists catalog.json + catalog.signature in the data dir.
func (s *Service) PublishLocal() (int, error) {
	d := s.BuildLocal()
	raw, err := json.Marshal(d)
	if err != nil {
		return 0, err
	}
	sig := s.kp.Sign(raw)
	if err := os.WriteFile(filepath.Join(s.dir, "catalog.json"), raw, 0o644); err != nil {
		return 0, err
	}
	if err := os.WriteFile(filepath.Join(s.dir, "catalog.signature"), []byte(sig), 0o644); err != nil {
		return 0, err
	}
	_ = s.st.SetSetting("catalog_version", d.Version)
	return len(raw), nil
}

// Latest returns the persisted, locally-signed document bytes and signature so
// this node can serve GET /v1/latest to downstream installs.
func (s *Service) Latest() ([]byte, string, bool) {
	raw, err := os.ReadFile(filepath.Join(s.dir, "catalog.json"))
	if err != nil {
		return nil, "", false
	}
	sigB, err := os.ReadFile(filepath.Join(s.dir, "catalog.signature"))
	if err != nil {
		return nil, "", false
	}
	return raw, string(sigB), true
}
