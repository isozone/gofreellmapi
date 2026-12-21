package store

// CountSummary returns dashboard entity counts.
func (s *Store) CountSummary() map[string]int64 {
	count := func(q string) int64 {
		var n int64
		_ = s.DB.QueryRow(q).Scan(&n)
		return n
	}
	return map[string]int64{
		"models":     count(`SELECT COUNT(*) FROM models`),
		"enabled":    count(`SELECT COUNT(*) FROM models WHERE enabled=1`),
		"media":      count(`SELECT COUNT(*) FROM media_models`),
		"embeddings": count(`SELECT COUNT(*) FROM embedding_models`),
		"providers":  count(`SELECT COUNT(*) FROM providers WHERE enabled=1`),
		"keys":       count(`SELECT COUNT(*) FROM api_keys WHERE enabled=1`),
		"sources":    count(`SELECT COUNT(*) FROM catalog_sources`),
	}
}
