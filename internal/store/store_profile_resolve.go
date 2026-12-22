package store

// GetProfileModelSet returns the set of enabled model keys (platform:model) for a profile name.
func (s *Store) GetProfileModelSet(name string) (map[string]bool, error) {
	rows, err := s.DB.Query(`
		SELECT pm.model_db_id, m.platform, m.model_id
		FROM profiles p
		JOIN profile_models pm ON pm.profile_id=p.id
		JOIN models m ON m.id=pm.model_db_id
		WHERE p.name=? AND m.enabled=1 AND pm.enabled=1
		ORDER BY pm.priority`, name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	set := map[string]bool{}
	for rows.Next() {
		var dbID int64
		var platform, modelID string
		if err := rows.Scan(&dbID, &platform, &modelID); err != nil {
			return nil, err
		}
		set[platform+":"+modelID] = true
	}
	return set, rows.Err()
}
