package store

import (
	"database/sql"
	"strings"
)

// Times and steps of the history are in seconds.

// Point is the average of a value over a period that starts at a time.
type Point struct {
	Series string
	Time   int64
	Value  float64
	// Count is how many saved values the average is made of.
	Count int64
}

// SaveValues saves one value for each series.
func (s *Store) SaveValues(step, time int64, values map[string]float64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for name, value := range values {
		if _, err := tx.Exec("INSERT OR IGNORE INTO history_series (name) VALUES (?)", name); err != nil {
			return err
		}
		_, err := tx.Exec("INSERT OR REPLACE INTO history SELECT id, ?, ?, ? FROM history_series WHERE name = ?", step, time, value, name)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

// RollUp averages the values of one step into the periods of a longer one.
func (s *Store) RollUp(from, to, since int64) error {
	_, err := s.db.Exec(`INSERT OR REPLACE INTO history
		SELECT series, ?2, time / ?2 * ?2 AS period, avg(value) FROM history
		WHERE series IN (SELECT id FROM history_series) AND step = ?1 AND time >= ?3 / ?2 * ?2
		GROUP BY series, period`, from, to, since)
	return err
}

// DeleteValues forgets the values of one step from before a time.
func (s *Store) DeleteValues(step, before int64) error {
	_, err := s.db.Exec("DELETE FROM history WHERE series IN (SELECT id FROM history_series) AND step = ? AND time < ?", step, before)
	return err
}

// Values returns the averages over periods of the given length, the oldest first.
func (s *Store) Values(names []string, step, period, since int64) ([]Point, error) {
	if len(names) == 0 {
		return nil, nil
	}
	values := []any{period, period, step, since}
	for _, name := range names {
		values = append(values, name)
	}
	rows, err := s.db.Query(`SELECT name, time / ? * ? AS period, avg(value), count(*) FROM history
		JOIN history_series ON history_series.id = series
		WHERE step = ? AND time >= ? AND name IN (?`+strings.Repeat(", ?", len(names)-1)+`)
		GROUP BY series, period ORDER BY period`, values...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var points []Point
	for rows.Next() {
		var point Point
		if err := rows.Scan(&point.Series, &point.Time, &point.Value, &point.Count); err != nil {
			return nil, err
		}
		points = append(points, point)
	}
	return points, rows.Err()
}

// Moment is the state of everything at one time.
type Moment struct {
	Time int64
	// Base is the time of the moment that this one was compressed against. It is
	// the same as Time for one that stands alone.
	Base int64
	// Rank tells how long the moment is kept. Higher ones stay longer.
	Rank    int
	Content []byte
	// BaseContent is only set when reading.
	BaseContent []byte
}

func (s *Store) SaveMoment(moment Moment) error {
	_, err := s.db.Exec("INSERT OR REPLACE INTO moments VALUES (?, ?, ?, ?)", moment.Time, moment.Base, moment.Rank, moment.Content)
	return err
}

// Moments returns the last moment in each of several periods that follow each
// other. The key is the number of the period.
func (s *Store) Moments(from, period int64, count int) (map[int]Moment, error) {
	rows, err := s.db.Query(`SELECT number, moment.time, moment.base, moment.rank, moment.content, base.content
		FROM (SELECT (time - ?1) / ?2 AS number, max(time) AS newest FROM moments WHERE time >= ?1 AND time < ?1 + ?2 * ?3 GROUP BY number)
		JOIN moments AS moment ON moment.time = newest
		JOIN moments AS base ON base.time = moment.base`, from, period, count)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	moments := map[int]Moment{}
	for rows.Next() {
		var number int
		var moment Moment
		if err := rows.Scan(&number, &moment.Time, &moment.Base, &moment.Rank, &moment.Content, &moment.BaseContent); err != nil {
			return nil, err
		}
		moments[number] = moment
	}
	return moments, rows.Err()
}

// DeleteMoments forgets those up to a rank from before a time.
func (s *Store) DeleteMoments(rank int, before int64) error {
	_, err := s.db.Exec("DELETE FROM moments WHERE time < ? AND rank <= ?", before, rank)
	return err
}

// HistorySize describes the space that the history takes.
type HistorySize struct {
	// Since is when the oldest period starts, or zero without any history.
	Since int64 `json:"since"`
	Bytes int64 `json:"bytes"`
}

func (s *Store) HistorySize() (HistorySize, error) {
	// A row with a value takes about this many bytes in the file.
	const valueBytes = 22
	var size HistorySize
	err := s.db.QueryRow(`SELECT coalesce((SELECT min(time) FROM (SELECT min(time) AS time FROM history UNION ALL SELECT min(time) FROM moments)), 0),
		(SELECT coalesce(sum(length(content)), 0) FROM moments) + (SELECT count(*) FROM history) * ?`, valueBytes).Scan(&size.Since, &size.Bytes)
	return size, err
}

// Alert is something that needed a look for some time.
type Alert struct {
	ID int64 `json:"id"`
	// Key is the same when the same thing happens again.
	Key string `json:"key"`
	// Source is the device that it is about.
	Source string `json:"source"`
	// Device is the name that the device had, or empty when the title is enough.
	Device string `json:"device"`
	// Level is the most serious one it reached.
	Level string `json:"level"`
	Title string `json:"title"`
	Page  string `json:"page"`

	StartedAt int64 `json:"startedAt"`
	// EndedAt is nil while it lasts.
	EndedAt *int64 `json:"endedAt"`

	// Told is the level of the last message about it, or empty.
	Told string `json:"-"`
}

// SaveAlert adds the alert when it has no ID yet.
func (s *Store) SaveAlert(alert *Alert) error {
	values := []any{alert.Key, alert.Source, alert.Device, alert.Level, alert.Title, alert.Page, alert.StartedAt, alert.EndedAt, alert.Told}
	if alert.ID != 0 {
		_, err := s.db.Exec(`UPDATE alerts SET key = ?, source = ?, device = ?, level = ?, title = ?, page = ?, started_at = ?, ended_at = ?, told = ?
			WHERE id = ?`, append(values, alert.ID)...)
		return err
	}
	result, err := s.db.Exec(`INSERT INTO alerts (key, source, device, level, title, page, started_at, ended_at, told)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, values...)
	if err != nil {
		return err
	}
	alert.ID, err = result.LastInsertId()
	return err
}

const alertColumns = "SELECT id, key, source, device, level, title, page, started_at, ended_at, told FROM alerts "

// OpenAlerts returns those that have not ended.
func (s *Store) OpenAlerts() ([]Alert, error) {
	return scanAlerts(s.db.Query(alertColumns + "WHERE ended_at IS NULL"))
}

// Alerts returns those that lasted into a period, the newest first.
func (s *Store) Alerts(from, to int64, limit int) ([]Alert, error) {
	return scanAlerts(s.db.Query(alertColumns+"WHERE (ended_at IS NULL OR ended_at >= ?) AND started_at <= ? ORDER BY started_at DESC LIMIT ?", from, to, limit))
}

func scanAlerts(rows *sql.Rows, err error) ([]Alert, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	alerts := []Alert{}
	for rows.Next() {
		var alert Alert
		err := rows.Scan(&alert.ID, &alert.Key, &alert.Source, &alert.Device, &alert.Level, &alert.Title, &alert.Page,
			&alert.StartedAt, &alert.EndedAt, &alert.Told)
		if err != nil {
			return nil, err
		}
		alerts = append(alerts, alert)
	}
	return alerts, rows.Err()
}

// DeleteAlerts forgets those that ended before a time.
func (s *Store) DeleteAlerts(before int64) error {
	_, err := s.db.Exec("DELETE FROM alerts WHERE ended_at < ?", before)
	return err
}
