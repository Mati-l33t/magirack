package store

// PowerCut is a time without mains. Times are in seconds.
type PowerCut struct {
	StartedAt int64 `json:"startedAt"`
	// EndedAt is nil while the power is out.
	EndedAt *int64 `json:"endedAt"`
	// Off is true when the UPS was gone before the power came back.
	Off bool `json:"off"`
}

// SavePowerCut adds a power cut, or changes the one that began at the same time.
func (s *Store) SavePowerCut(cut PowerCut) error {
	_, err := s.db.Exec(`INSERT INTO power_cuts (started_at, ended_at, off) VALUES (?, ?, ?)
		ON CONFLICT (started_at) DO UPDATE SET ended_at = excluded.ended_at, off = excluded.off`, cut.StartedAt, cut.EndedAt, cut.Off)
	return err
}

// PowerCuts returns the newest first.
func (s *Store) PowerCuts(limit int) ([]PowerCut, error) {
	rows, err := s.db.Query("SELECT started_at, ended_at, off FROM power_cuts ORDER BY started_at DESC LIMIT ?", limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cuts := []PowerCut{}
	for rows.Next() {
		var cut PowerCut
		if err := rows.Scan(&cut.StartedAt, &cut.EndedAt, &cut.Off); err != nil {
			return nil, err
		}
		cuts = append(cuts, cut)
	}
	return cuts, rows.Err()
}

func (s *Store) DeletePowerCuts(before int64) error {
	_, err := s.db.Exec("DELETE FROM power_cuts WHERE started_at < ?", before)
	return err
}
