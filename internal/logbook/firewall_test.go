package logbook

import (
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/Mati-l33t/magirack/internal/pfsense"
	"github.com/Mati-l33t/magirack/internal/store"
)

const everTime = 1 << 62

func newFirewall(t *testing.T) *Firewall {
	t.Helper()
	database, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	power, err := NewPower(database, log)
	if err != nil {
		t.Fatal(err)
	}
	return NewFirewall(database, power, log)
}

func filterLine(at time.Time, number int64, target string) pfsense.Line {
	return pfsense.Line{Time: at.UnixMicro() + number, Program: "filterlog", Text: "7,,,103,em1,match,block,in,4,0x0,,241,1,0,none,6,tcp,44,198.51.100.23,203.0.113.4,41000," + target + ",0,S"}
}

func TestEqualPacketsBecomeOneEntry(t *testing.T) {
	book := newFirewall(t)
	start := time.Now().Add(-time.Hour).Truncate(time.Second)
	receive := func(lines ...pfsense.Line) int64 {
		known, err := book.Receive(pfsense.Report{Sent: time.Now().UnixMilli(), Log: lines})
		if err != nil {
			t.Fatal(err)
		}
		return known
	}
	receive(filterLine(start, 1, "23"), filterLine(start, 2, "23"), filterLine(start.Add(time.Second), 3, "22"))
	// The next report adds to the entry, until a minute is over.
	last := filterLine(start.Add(70*time.Second), 5, "23")
	if known := receive(filterLine(start.Add(50*time.Second), 4, "23"), last); known != last.Time {
		t.Errorf("the newest time is %d instead of %d", known, last.Time)
	}
	entries, err := book.Packets(store.PacketQuery{Before: everTime, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	var counts []int
	for _, entry := range entries {
		counts = append(counts, entry.Count)
	}
	if len(counts) != 3 || counts[0] != 1 || counts[1] != 1 || counts[2] != 3 {
		t.Errorf("counts from the newest on: %v", counts)
	}
	totals, err := book.Totals(24 * time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if totals.Blocked != 5 || totals.SourceCount != 1 || totals.Targets[0].Port != 23 || totals.Targets[0].Count != 4 || totals.Sources[0].Count != 5 {
		t.Errorf("totals: %+v", totals)
	}
	for search, want := range map[string]int{"198.51": 3, "22": 1, "tcp": 3, "udp": 0, "%": 0, "7": 0} {
		if found, err := book.Packets(store.PacketQuery{Before: everTime, Limit: 10, Search: search}); err != nil || len(found) != want {
			t.Errorf("%q finds %d entries instead of %d (%v)", search, len(found), want, err)
		}
	}
	found, err := book.Packets(store.PacketQuery{Before: everTime, Limit: 10, Search: "deny", Rules: []string{"103"}, Blocked: new(true)})
	if err != nil || len(found) != 3 {
		t.Errorf("the name of the rule finds %d entries (%v)", len(found), err)
	}
}

func TestDescribe(t *testing.T) {
	tests := []struct {
		program, text, topic string
		level                int
	}{
		{"dpinger", "WAN 1.1.1.1: Alarm latency 9123us stddev 1204us loss 22%", topicInternet, levelWarning},
		{"dpinger", "WAN 1.1.1.1: Clear latency 9123us stddev 1204us loss 2%", topicInternet, levelInfo},
		{"php-fpm", "/index.php: Successful login for user 'admin' from: 192.0.2.10", topicAccess, levelNotice},
		{"php-fpm", "/rc.dyndns.update: phpDynDNS (home): (Success) IP Address Updated Successfully!", topicInternet, levelInfo},
		{"kernel", "em0: link state changed to DOWN", topicSystem, levelWarning},
		{"kernel", "arp: 192.0.2.4 moved from aa to bb on em0", topicDevices, levelInfo},
		{"openvpn", "TLS Error: TLS key negotiation failed", topicVPN, levelError},
		{"php", "finished with 0 errors", topicSystem, levelInfo},
	}
	for _, test := range tests {
		got := describe(pfsense.Line{Program: test.program, Text: test.text})
		if got.Topic != test.topic || got.Level != test.level {
			t.Errorf("%s: %s, level %d instead of %s, level %d", test.text, got.Topic, got.Level, test.topic, test.level)
		}
	}
	if got := describe(pfsense.Line{Program: "x", Text: "failed", Level: new(6)}); got.Level != 6 {
		t.Errorf("the own level of a line became %d", got.Level)
	}
}

func TestFirewallLog(t *testing.T) {
	book := newFirewall(t)
	now := time.Now()
	line := func(number int64, program, text string) pfsense.Line {
		return pfsense.Line{Time: now.UnixMicro() + number, Program: program, Text: text}
	}
	report := pfsense.Report{Sent: now.UnixMilli(), Log: []pfsense.Line{
		line(1, "dhcpd", "DHCPACK on 192.0.2.4"), line(2, "cron", "(root) CMD"), line(3, "sshguard", "Now monitoring attacks."), line(4, "openvpn", "TLS Error: failed"),
	}}
	for range 2 {
		if _, err := book.Receive(report); err != nil {
			t.Fatal(err)
		}
	}
	for topic, want := range map[string]int{"": 2, topicVPN: 1, topicDevices: 1, topicAccess: 0} {
		if lines, err := book.Lines(store.LogQuery{Before: everTime, Level: 7, Limit: 10}, topic); err != nil || len(lines) != want {
			t.Errorf("topic %q has %d lines instead of %d (%v)", topic, len(lines), want, err)
		}
	}
	// After the clock was wrong, the firewall must not wait for the future.
	future := pfsense.Report{Sent: now.UnixMilli(), Log: []pfsense.Line{{Time: now.Add(48 * time.Hour).UnixMicro(), Program: "kernel", Text: "x"}}}
	if known, err := book.Receive(future); err != nil || known != now.UnixMilli()*1000 {
		t.Errorf("the newest time is %d (%v)", known, err)
	}
	if err := book.Forget(); err != nil {
		t.Fatal(err)
	}
	if lines, _ := book.Lines(store.LogQuery{Before: everTime, Level: 7, Limit: 10}, ""); len(lines) != 0 {
		t.Errorf("%d lines are left", len(lines))
	}
}
