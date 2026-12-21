package store

// ModelChain is one provider row in a unified model's fallback chain.
type ModelChain struct {
	ID               int64  `json:"ID"`
	Platform         string `json:"Platform"`
	ModelID          string `json:"ModelID"`
	Priority         int    `json:"Priority"`
	Enabled          bool   `json:"Enabled"`
	Source           string `json:"Source"`
	IntelligenceRank int    `json:"IntelligenceRank"`
}

// ListChatChains returns every chat model row (enabled + disabled) for the
// fallback editor, ordered by model_id then priority.
func (s *Store) ListChatChains() ([]ModelChain, error) {
	rows, err := s.DB.Query(`SELECT id,platform,model_id,COALESCE(priority,0),enabled,source,COALESCE(intelligence_rank,0)
		FROM models ORDER BY model_id, priority, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ModelChain{}
	for rows.Next() {
		var c ModelChain
		var en int
		if err := rows.Scan(&c.ID, &c.Platform, &c.ModelID, &c.Priority, &en, &c.Source, &c.IntelligenceRank); err != nil {
			return nil, err
		}
		c.Enabled = en == 1
		out = append(out, c)
	}
	return out, rows.Err()
}

// SetModelFallback updates a model row's fallback priority + enabled flag.
func (s *Store) SetModelFallback(id int64, priority int, enabled bool) error {
	_, err := s.DB.Exec(`UPDATE models SET priority=?, enabled=? WHERE id=?`, priority, b2i(enabled), id)
	return err
}
