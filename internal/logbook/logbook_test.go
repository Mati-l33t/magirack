package logbook

import (
	"log/slog"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/Mati-l33t/magirack/internal/nas"
	"github.com/Mati-l33t/magirack/internal/store"
)

// server is not the first one, so that a forgotten number is noticed.
const server = 4

type bench struct {
	t        *testing.T
	database *store.Store
	book     *Book
	now      time.Time
}

func newBench(t *testing.T) *bench {
	t.Helper()
	database, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	b := &bench{t: t, database: database, now: time.Now().Add(-48 * time.Hour).Truncate(time.Second)}
	b.restart()
	return b
}

func (b *bench) restart() {
	b.book = New(b.database, slog.New(slog.DiscardHandler))
	b.book.now = func() time.Time { return b.now }
}

func from(source string, line nas.LogLine) nas.LogLine {
	line.Source = source
	return line
}

func (b *bench) line(ago time.Duration, level int, text string) nas.LogLine {
	return nas.LogLine{Time: b.now.Add(-ago).UnixMicro(), Level: level, Source: "kernel", Text: text}
}

func (b *bench) receive(boot string, uptime time.Duration, lines ...nas.LogLine) bool {
	return b.book.Receive(server, nas.Report{Boot: boot, Uptime: uptime.Seconds(), Log: lines})
}

func (b *bench) stops(want int) []Stop {
	b.t.Helper()
	stops, err := b.book.Stops(server)
	if err != nil || len(stops) != want {
		b.t.Fatalf("%d stops, want %d, error %v", len(stops), want, err)
	}
	return stops
}

func TestFreeze(t *testing.T) {
	b := newBench(t)
	b.receive("first", time.Hour, b.line(0, 6, "all is well"))
	b.now = b.now.Add(time.Minute)
	b.receive("first", time.Hour+time.Minute, b.line(0, 3, "ata3.00: exception Emask 0x0 SAct 0x0 frozen"), b.line(0, 3, "ata3: hard resetting link"))
	last := b.now
	b.stops(0)

	b.now = b.now.Add(3 * time.Hour)
	b.restart()
	if !b.receive("second", 5*time.Minute, b.line(4*time.Minute, 5, "Linux version 6.12")) {
		t.Error("the crash is not news")
	}
	stop := b.stops(1)[0]
	if stop.Clean || stop.StoppedAt != last.Unix() || stop.BackAt != b.now.Add(-5*time.Minute).Unix() {
		t.Errorf("stop = %+v, want one at %d", stop, last.Unix())
	}
	if len(stop.Signs) != 1 || stop.Signs[0].Title != "A disk did not answer" || stop.Signs[0].Count != 2 {
		t.Errorf("signs = %+v", stop.Signs)
	}
	b.now = b.now.Add(25 * time.Hour)
	if b.receive("second", 25*time.Hour) {
		t.Error("the crash is still news after a day")
	}
	b.stops(1)
}

func TestShutdown(t *testing.T) {
	for _, text := range []string{"System is rebooting.", "System is powering down.", "The system will reboot now!", "Reached target reboot.target - System Reboot."} {
		b := newBench(t)
		b.receive("first", time.Hour, b.line(0, 6, "all is well"))
		b.now = b.now.Add(3 * time.Minute)
		// The last lines come after the restart, from the disk of the NAS.
		b.receive("second", time.Minute, from("systemd-logind", b.line(2*time.Minute, 5, text)), b.line(30*time.Second, 6, "started"))
		if stop := b.stops(1)[0]; !stop.Clean || len(stop.Signs) != 0 {
			t.Errorf("%q: stop = %+v", text, stop)
		}
	}
}

func TestSignedOut(t *testing.T) {
	b := newBench(t)
	b.receive("first", time.Hour, from("systemd", b.line(0, 6, "Reached target shutdown.target - Shutdown.")), from("smbd", b.line(0, 6, "The system will reboot")))
	b.now = b.now.Add(time.Hour)
	b.receive("second", time.Minute)
	if stop := b.stops(1)[0]; stop.Clean {
		t.Error("a user who signed out counts as a shutdown")
	}
}

func TestLostConnection(t *testing.T) {
	b := newBench(t)
	b.receive("first", time.Hour)
	b.now = b.now.Add(2 * time.Hour)
	b.receive("first", 3*time.Hour)
	b.stops(0)
	if err := b.book.Forget(server); err != nil {
		t.Fatal(err)
	}
	b.receive("of another server", time.Hour)
	b.stops(0)
}

func TestSeveralNAS(t *testing.T) {
	b := newBench(t)
	b.receive("first", time.Hour, b.line(0, 6, "all is well"))
	b.now = b.now.Add(time.Hour)
	if b.book.Receive(server+1, nas.Report{Boot: "of another server", Uptime: 60}) {
		t.Error("another server counts as a restart")
	}
	b.stops(0)
	if !b.receive("second", time.Minute) || b.book.Receive(server+1, nas.Report{Boot: "of another server", Uptime: 60}) {
		t.Error("the crash is not only news about its own server")
	}
	if lines, err := b.book.Lines(server+1, store.LogQuery{Before: b.now.UnixMicro(), Level: 7, Limit: 10}); err != nil || len(lines) != 0 {
		t.Errorf("lines = %+v, %v", lines, err)
	}
}

func TestLines(t *testing.T) {
	b := newBench(t)
	first := b.line(time.Minute, 6, "100% done")
	b.receive("first", time.Hour, first, b.line(30*time.Second, 3, "something failed"))
	b.receive("first", time.Hour, first, b.line(0, 4, "100 done"))
	tests := []struct {
		query store.LogQuery
		want  int
	}{
		{store.LogQuery{Level: 7, Limit: 10}, 3},
		{store.LogQuery{Level: 7, Limit: 2}, 2},
		{store.LogQuery{Level: 4, Limit: 10}, 2},
		{store.LogQuery{Level: 7, Limit: 10, Search: "100%"}, 1},
		{store.LogQuery{Level: 7, Limit: 10, Search: "KERNEL something"}, 1},
		{store.LogQuery{Level: 7, Limit: 10, Before: b.now.UnixMicro()}, 2},
	}
	for _, test := range tests {
		if test.query.Before == 0 {
			test.query.Before = b.now.Add(time.Second).UnixMicro()
		}
		lines, err := b.book.Lines(server, test.query)
		if err != nil || len(lines) != test.want {
			t.Errorf("%+v: %d lines, want %d, error %v", test.query, len(lines), test.want, err)
		}
	}
}

// A broken or hostile NAS must not fill the disk.
func TestTooMuchLog(t *testing.T) {
	b := newBench(t)
	lines := make([]nas.LogLine, mostAtOnce+500)
	for index := range lines {
		lines[index] = b.line(time.Duration(len(lines)-index)*time.Millisecond, 6, strings.Repeat("ä", longestText))
	}
	b.receive("first", time.Hour, lines...)
	saved, err := b.book.Lines(server, store.LogQuery{Before: b.now.Add(time.Second).UnixMicro(), Level: 7, Limit: len(lines)})
	if err != nil || len(saved) != mostAtOnce || saved[len(saved)-1].Time != lines[len(lines)-1].Time {
		t.Fatalf("%d lines, %v", len(saved), err)
	}
	if text := saved[0].Text; len(text) > longestText || !utf8.ValidString(text) {
		t.Errorf("a text of %d bytes", len(text))
	}
	b.book.part(server).added = cleanAfter
	b.receive("first", time.Hour)
	if b.book.part(server).added != 0 {
		t.Error("many new lines have to be followed by a cleaning")
	}
}

func TestCleaning(t *testing.T) {
	b := newBench(t)
	b.receive("first", time.Hour, b.line(0, 6, "before the freeze"))
	b.now = b.now.Add(time.Hour)
	b.receive("second", time.Minute)
	b.now = b.now.Add(24 * time.Hour)
	b.receive("second", 24*time.Hour, b.line(0, 6, "an ordinary day"))
	b.now = b.now.Add(keepLines + time.Hour)
	b.receive("second", keepLines, b.line(0, 6, "now"))
	lines, err := b.book.Lines(server, store.LogQuery{Before: b.now.Add(time.Second).UnixMicro(), Level: 7, Limit: 10})
	if err != nil || len(lines) != 2 || lines[0].Text != "before the freeze" || lines[1].Text != "now" {
		t.Errorf("lines = %+v, %v", lines, err)
	}
}
