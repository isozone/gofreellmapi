package store

type Profile struct {
	ID         int64  `json:"ID"`
	Name       string `json:"Name"`
	Emoji      string `json:"Emoji"`
	Color      string `json:"Color"`
	AutoSort   string `json:"AutoSort"`
	SortOrder  int    `json:"SortOrder"`
	IsFavorite bool   `json:"IsFavorite"`
	ModelCount int    `json:"ModelCount"`
}

type ProfileModel struct {
	ModelDBID int64  `json:"ModelDBID"`
	Platform  string `json:"Platform"`
	ModelID   string `json:"ModelID"`
	Priority  int    `json:"Priority"`
	Enabled   bool   `json:"Enabled"`
}

func (s *Store) CreateProfile(name, emoji, color, autoSort string, sortOrder int) (int64, error) {
	if color == "" {
		color = "#6366f1"
	}
	r, err := s.DB.Exec(`INSERT INTO profiles(name,emoji,color,auto_sort,sort_order,created_at) VALUES(?,?,?,?,?,?)
		ON CONFLICT(name) DO UPDATE SET emoji=excluded.emoji, color=excluded.color, auto_sort=excluded.auto_sort, sort_order=excluded.sort_order`,
		name, emoji, color, autoSort, sortOrder, now())
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}

func (s *Store) UpdateProfile(id int64, name, emoji, color, autoSort string, sortOrder int, favorite bool) error {
	_, err := s.DB.Exec(`UPDATE profiles SET name=?, emoji=?, color=?, auto_sort=?, sort_order=?, is_favorite=? WHERE id=?`,
		name, emoji, color, autoSort, sortOrder, b2i(favorite), id)
	return err
}

func (s *Store) DeleteProfile(id int64) error {
	_, err := s.DB.Exec(`DELETE FROM profiles WHERE id=?`, id)
	return err
}

func (s *Store) ListProfiles() ([]Profile, error) {
	rows, err := s.DB.Query(`SELECT p.id,p.name,p.emoji,p.color,COALESCE(p.auto_sort,''),p.sort_order,p.is_favorite,
		(SELECT COUNT(*) FROM profile_models pm WHERE pm.profile_id=p.id)
		FROM profiles p ORDER BY p.sort_order, p.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Profile{}
	for rows.Next() {
		var p Profile
		var fav int
		if err := rows.Scan(&p.ID, &p.Name, &p.Emoji, &p.Color, &p.AutoSort, &p.SortOrder, &fav, &p.ModelCount); err != nil {
			return nil, err
		}
		p.IsFavorite = fav == 1
		out = append(out, p)
	}
	return out, rows.Err()
}

// SetProfileModels replaces a profile's model set with the given ordered db ids.
func (s *Store) SetProfileModels(profileID int64, modelDBIDs []int64) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM profile_models WHERE profile_id=?`, profileID); err != nil {
		tx.Rollback()
		return err
	}
	for i, mid := range modelDBIDs {
		if _, err := tx.Exec(`INSERT INTO profile_models(profile_id,model_db_id,priority,enabled) VALUES(?,?,?,1)
			ON CONFLICT(profile_id,model_db_id) DO UPDATE SET priority=excluded.priority`, profileID, mid, i); err != nil {
			tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) ListProfileModels(profileID int64) ([]ProfileModel, error) {
	rows, err := s.DB.Query(`SELECT pm.model_db_id,m.platform,m.model_id,pm.priority,pm.enabled
		FROM profile_models pm JOIN models m ON m.id=pm.model_db_id
		WHERE pm.profile_id=? ORDER BY pm.priority`, profileID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ProfileModel{}
	for rows.Next() {
		var m ProfileModel
		var en int
		if err := rows.Scan(&m.ModelDBID, &m.Platform, &m.ModelID, &m.Priority, &en); err != nil {
			return nil, err
		}
		m.Enabled = en == 1
		out = append(out, m)
	}
	return out, rows.Err()
}
