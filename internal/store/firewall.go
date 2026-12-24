package store

import (
	"fmt"
	"strings"
)

// Packets are one or more equal packets that the firewall blocked or allowed.
type Packets struct {
	// Time and Until are when the first and the last one came, in microseconds.
	Time    int64 `json:"time"`
	Until   int64 `json:"until"`
	Count   int   `json:"count"`
	Blocked bool  `json:"blocked"`
	// Incoming is true for packets that came into the interface.
	Incoming bool   `json:"incoming"`
	Device   string `json:"device"`
	Protocol string `json:"protocol"`
	Source   string `json:"source"`
	// SourcePort is the one of the first packet. Ports are zero for protocols without them.
	SourcePort int    `json:"sourcePort"`
	Target     string `json:"target"`
	TargetPort int    `json:"targetPort"`
	// Rule is the number of the rule that decided.
	Rule string `json:"rule"`
}

const packetColumns = "time, until, count, blocked, incoming, device, protocol, source, source_port, target, target_port, rule"

// SavePackets adds entries, or replaces those that start at the same time.
func (s *Store) SavePackets(list []*Packets) error {
	if len(list) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	save, err := tx.Prepare("INSERT OR REPLACE INTO packets (" + packetColumns + ") VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)")
	if err != nil {
		return err
	}
	defer save.Close()
	for _, p := range list {
		if _, err := save.Exec(p.Time, p.Until, p.Count, p.Blocked, p.Incoming, p.Device, p.Protocol, p.Source, p.SourcePort, p.Target, p.TargetPort, p.Rule); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// PacketQuery chooses entries of the firewall log.
type PacketQuery struct {
	Before int64
	// Blocked is nil for both kinds.
	Blocked *bool
	// Search is a part of an address, a protocol or a port.
	Search string
	// Addresses, Rules and Devices are found as well, because their names match the search.
	Addresses, Rules, Devices []string
	Limit                     int
}

// Packets returns the newest matching entries first.
func (s *Store) Packets(query PacketQuery) ([]Packets, error) {
	conditions, values := []string{"time < ?"}, []any{query.Before}
	if query.Blocked != nil {
		conditions, values = append(conditions, "blocked = ?"), append(values, *query.Blocked)
	}
	if query.Search != "" {
		pattern := containing(query.Search)
		matches := []string{`source LIKE ? ESCAPE '\'`, `target LIKE ? ESCAPE '\'`, "protocol = ?", "target_port = ?", "source_port = ?"}
		values = append(values, pattern, pattern, strings.ToLower(query.Search), query.Search, query.Search)
		for column, names := range map[string][]string{"source": query.Addresses, "target": query.Addresses, "rule": query.Rules, "device": query.Devices} {
			if len(names) == 0 {
				continue
			}
			matches = append(matches, column+" IN (?"+strings.Repeat(", ?", len(names)-1)+")")
			for _, name := range names {
				values = append(values, name)
			}
		}
		conditions = append(conditions, "("+strings.Join(matches, " OR ")+")")
	}
	rows, err := s.db.Query("SELECT "+packetColumns+" FROM packets WHERE "+strings.Join(conditions, " AND ")+" ORDER BY time DESC LIMIT ?", append(values, query.Limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Packets{}
	for rows.Next() {
		var p Packets
		if err := rows.Scan(&p.Time, &p.Until, &p.Count, &p.Blocked, &p.Incoming, &p.Device, &p.Protocol, &p.Source, &p.SourcePort, &p.Target, &p.TargetPort, &p.Rule); err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	return list, rows.Err()
}

// PacketCount is how many packets had something in common.
type PacketCount struct {
	Address  string `json:"address"`
	Protocol string `json:"protocol"`
	Port     int    `json:"port"`
	Count    int    `json:"count"`
}

// PacketTotals sums up a part of the firewall log.
type PacketTotals struct {
	// Since is the time of the first entry in microseconds, or zero.
	Since   int64 `json:"since"`
	Blocked int   `json:"blocked"`
	Allowed int   `json:"allowed"`
	// SourceCount is the number of different addresses that were blocked.
	SourceCount int `json:"sourceCount"`
	// Sources and Targets are the most frequent ones that were blocked. Targets are ports.
	Sources []PacketCount `json:"sources"`
	Targets []PacketCount `json:"targets"`
}

// PacketTotals looks at the entries from a time on.
func (s *Store) PacketTotals(from int64, most int) (PacketTotals, error) {
	totals := PacketTotals{}
	err := s.db.QueryRow(`SELECT coalesce(min(time), 0), coalesce(sum(iif(blocked, count, 0)), 0), coalesce(sum(iif(blocked, 0, count)), 0),
		count(DISTINCT iif(blocked, source, NULL)) FROM packets WHERE time >= ?`, from).Scan(&totals.Since, &totals.Blocked, &totals.Allowed, &totals.SourceCount)
	if err != nil {
		return totals, err
	}
	if totals.Sources, err = s.countPackets("source, '', 0", "1", from, most); err != nil {
		return totals, err
	}
	totals.Targets, err = s.countPackets("'', protocol, target_port", "target_port > 0", from, most)
	return totals, err
}

// countPackets groups blocked packets by an address, a protocol and a port.
func (s *Store) countPackets(columns, condition string, from int64, most int) ([]PacketCount, error) {
	rows, err := s.db.Query(fmt.Sprintf(`SELECT %s, sum(count) AS total FROM packets WHERE time >= ? AND blocked = 1 AND %s
		GROUP BY 1, 2, 3 ORDER BY total DESC LIMIT ?`, columns, condition), from, most)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []PacketCount{}
	for rows.Next() {
		var entry PacketCount
		if err := rows.Scan(&entry.Address, &entry.Protocol, &entry.Port, &entry.Count); err != nil {
			return nil, err
		}
		list = append(list, entry)
	}
	return list, rows.Err()
}

// FirewallLine is one entry of the logs of the firewall.
type FirewallLine struct {
	LogLine
	Topic string
}

// SaveFirewallLog adds lines. Those that are known already are left out.
func (s *Store) SaveFirewallLog(lines []FirewallLine) error {
	if len(lines) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	insert, err := tx.Prepare("INSERT OR IGNORE INTO firewall_log (time, topic, source, text, level) VALUES (?, ?, ?, ?, ?)")
	if err != nil {
		return err
	}
	defer insert.Close()
	for _, line := range lines {
		if _, err := insert.Exec(line.Time, line.Topic, line.Source, line.Text, line.Level); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// FirewallLog returns the newest matching lines, the oldest of them first. An
// empty topic stands for all.
func (s *Store) FirewallLog(query LogQuery, topic string) ([]LogLine, error) {
	rows, err := s.db.Query(`SELECT time, level, source, text FROM (
			SELECT * FROM firewall_log WHERE time >= ? AND time < ? AND level <= ? AND ? IN ('', topic) AND source || ' ' || text LIKE ? ESCAPE '\'
			ORDER BY time DESC LIMIT ?
		) ORDER BY time`, query.From, query.Before, query.Level, topic, containing(query.Search), query.Limit)
	return readLines(rows, err)
}

// LastFirewallTime returns the time of the newest entry about the firewall, or zero.
func (s *Store) LastFirewallTime() (time int64, err error) {
	err = s.db.QueryRow(`SELECT max(coalesce((SELECT max(until) FROM packets WHERE time > (SELECT max(time) FROM packets) - 3600000000), 0),
		coalesce((SELECT max(time) FROM firewall_log), 0))`).Scan(&time)
	return time, err
}

// CleanFirewall deletes entries from before a time, and the oldest ones when there are too many.
func (s *Store) CleanFirewall(packetsBefore, logBefore int64, mostPackets, mostLines int) error {
	for table, limit := range map[string]struct {
		before int64
		most   int
	}{"packets": {packetsBefore, mostPackets}, "firewall_log": {logBefore, mostLines}} {
		if _, err := s.db.Exec("DELETE FROM "+table+" WHERE time < max(?, coalesce((SELECT time FROM "+table+" ORDER BY time DESC LIMIT 1 OFFSET ?), 0))", limit.before, limit.most); err != nil {
			return err
		}
	}
	return nil
}

// ForgetFirewall deletes everything about a firewall that is not connected any more.
func (s *Store) ForgetFirewall() error {
	_, err := s.db.Exec("DELETE FROM packets; DELETE FROM firewall_log")
	return err
}
