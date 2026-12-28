package store

import (
	"database/sql"
	"errors"
	"strings"
)

// LogLine is one entry of a system log.
type LogLine struct {
	// Time is in microseconds.
	Time int64 `json:"time"`
	// Level is the priority of syslog, from 0 for an emergency to 7 for details.
	Level  int    `json:"level"`
	Source string `json:"source"`
	Text   string `json:"text"`
}

// SaveLog adds lines to the log of a server. Those that are known already are left out.
func (s *Store) SaveLog(server int, lines []LogLine) error {
	if len(lines) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	insert, err := tx.Prepare("INSERT OR IGNORE INTO nas_log (server_id, time, source, text, level) VALUES (?, ?, ?, ?, ?)")
	if err != nil {
		return err
	}
	defer insert.Close()
	for _, line := range lines {
		if _, err := insert.Exec(server, line.Time, line.Source, line.Text, line.Level); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// LogQuery chooses lines of the log.
type LogQuery struct {
	// From and Before are times in microseconds.
	From, Before int64
	// Level is the least serious one that is included.
	Level int
	// Search has to be in the text or the source, unless it is empty.
	Search string
	Limit  int
}

// Log returns the newest matching lines, the oldest of them first.
func (s *Store) Log(server int, query LogQuery) ([]LogLine, error) {
	rows, err := s.db.Query(`SELECT time, level, source, text FROM (
			SELECT * FROM nas_log WHERE server_id = ? AND time >= ? AND time < ? AND level <= ? AND source || ' ' || text LIKE ? ESCAPE '\'
			ORDER BY time DESC LIMIT ?
		) ORDER BY time`, server, query.From, query.Before, query.Level, containing(query.Search), query.Limit)
	return readLines(rows, err)
}

// containing is a pattern for LIKE that finds a text anywhere.
func containing(text string) string {
	return "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(text) + "%"
}

func readLines(rows *sql.Rows, err error) ([]LogLine, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	lines := []LogLine{}
	for rows.Next() {
		var line LogLine
		if err := rows.Scan(&line.Time, &line.Level, &line.Source, &line.Text); err != nil {
			return nil, err
		}
		lines = append(lines, line)
	}
	return lines, rows.Err()
}

// LastLogTime returns the time of the newest line from before a time, or zero.
func (s *Store) LastLogTime(server int, before int64) (int64, error) {
	var time int64
	err := s.db.QueryRow("SELECT time FROM nas_log WHERE server_id = ? AND time < ? ORDER BY time DESC LIMIT 1", server, before).Scan(&time)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return time, err
}

// KeepLog lets the newest lines of a period stay longer than the others.
func (s *Store) KeepLog(server int, from, to int64, most int) error {
	_, err := s.db.Exec(`UPDATE nas_log SET kept = 1 WHERE server_id = ?4 AND time BETWEEN ?1 AND ?2 AND time >=
		coalesce((SELECT time FROM nas_log WHERE server_id = ?4 AND time BETWEEN ?1 AND ?2 ORDER BY time DESC LIMIT 1 OFFSET ?3), 0)`, from, to, most, server)
	return err
}

// CleanLog deletes old lines, and the oldest ones when there are too many.
func (s *Store) CleanLog(server int, before, keptBefore int64, most int) error {
	_, err := s.db.Exec("DELETE FROM nas_log WHERE server_id = ? AND (time < ? OR (kept = 0 AND time < ?))", server, keptBefore, before)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`DELETE FROM nas_log WHERE server_id = ?1 AND kept = 0 AND time <
		(SELECT time FROM nas_log WHERE server_id = ?1 AND kept = 0 ORDER BY time DESC LIMIT 1 OFFSET ?2)`, server, most)
	return err
}

// Stop is a time when a NAS went down and came back.
type Stop struct {
	ID int64 `json:"id"`
	// StoppedAt is the last sign of life, in seconds.
	StoppedAt int64 `json:"stoppedAt"`
	BackAt    int64 `json:"backAt"`
	// Clean is true when it was shut down or restarted on purpose.
	Clean bool `json:"clean"`
}

func (s *Store) SaveStop(server int, stop Stop) error {
	_, err := s.db.Exec("INSERT INTO nas_stops (server_id, stopped_at, back_at, clean) VALUES (?, ?, ?, ?)", server, stop.StoppedAt, stop.BackAt, stop.Clean)
	return err
}

// Stops returns the latest ones first.
func (s *Store) Stops(server, limit int) ([]Stop, error) {
	rows, err := s.db.Query("SELECT id, stopped_at, back_at, clean FROM nas_stops WHERE server_id = ? ORDER BY back_at DESC LIMIT ?", server, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	stops := []Stop{}
	for rows.Next() {
		var stop Stop
		if err := rows.Scan(&stop.ID, &stop.StoppedAt, &stop.BackAt, &stop.Clean); err != nil {
			return nil, err
		}
		stops = append(stops, stop)
	}
	return stops, rows.Err()
}

func (s *Store) DeleteStops(server int, before int64) error {
	_, err := s.db.Exec("DELETE FROM nas_stops WHERE server_id = ? AND back_at < ?", server, before)
	return err
}

// ForgetLog deletes everything about a NAS that is not connected any more.
func (s *Store) ForgetLog(server int) error {
	_, err := s.db.Exec("DELETE FROM nas_log WHERE server_id = ?1; DELETE FROM nas_stops WHERE server_id = ?1", server)
	return err
}
