// Package logbook keeps the system log of the NAS where a freeze of the NAS
// cannot take it away, and notices when it went down without a shutdown.
package logbook

import (
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Mati-l33t/magirack/internal/omv"
	"github.com/Mati-l33t/magirack/internal/store"
)

const (
	stateSetting = "nas-boot"

	// keepLines and mostLines limit the log. Lines around a stop stay for keepStops.
	keepLines = 14 * 24 * time.Hour
	keepStops = 366 * 24 * time.Hour
	mostLines = 100_000

	// noteEvery is how often the last sign of life is saved.
	noteEvery  = 30 * time.Second
	cleanEvery = 10 * time.Minute
	// sameBoot is how far the start of the same boot can seem to move.
	sameBoot = 2 * time.Minute

	// A stop is explained by what was in the log around it.
	beforeStop   = 30 * time.Minute
	afterStart   = 2 * time.Minute
	shutdownTime = 10 * time.Minute
	crashNews    = 24 * time.Hour
	stopLines    = 5000
	mostStops    = 50

	everything = 7
)

// shutdown is what systemd says when somebody turns the server off. It also has
// a shutdown target for every user who signs out, which means nothing here.
var shutdown = regexp.MustCompile(`(?i)system is (rebooting|powering down|powering off|halting)|the system will (reboot|power off|halt)|reached target .*(system (shutdown|reboot|power off|halt)|\b(reboot|power-off)\b)`)

func isShutdown(line store.LogLine) bool {
	return strings.HasPrefix(line.Source, "systemd") && shutdown.MatchString(line.Text)
}

// Book is the log of one NAS.
type Book struct {
	store *store.Store
	log   *slog.Logger
	now   func() time.Time

	mu      sync.Mutex
	state   state
	saved   time.Time
	cleaned time.Time
	// added counts the lines since then.
	added int
}

type state struct {
	// Boot is another ID after every start of the server.
	Boot string `json:"boot"`
	// Seen is the last sign of life, in seconds.
	Seen int64 `json:"seen"`
	// Crash is when it last started without a shutdown before, in seconds.
	Crash int64 `json:"crash"`
}

func New(database *store.Store, log *slog.Logger) (*Book, error) {
	book := &Book{store: database, log: log, now: time.Now}
	_, err := database.Setting(stateSetting, &book.state)
	return book, err
}

// Receive adds what a report of the NAS brings. It returns true for a day after
// the NAS went down without a shutdown.
func (b *Book) Receive(report omv.Report) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	received := newest(report.Log)
	lines := make([]store.LogLine, len(received))
	for index, line := range received {
		lines[index] = store.LogLine{Time: line.Time, Level: line.Level, Source: cut(line.Source, longestSource), Text: cut(line.Text, longestText)}
	}
	b.added += len(lines)
	b.report("saving the log of the NAS", b.store.SaveLog(lines))

	now := b.now()
	if report.Boot != "" && report.Boot != b.state.Boot {
		if b.state.Boot != "" {
			b.report("saving a stop of the NAS", b.noteStop(now.Add(-time.Duration(report.Uptime*float64(time.Second)))))
		}
		b.state.Boot, b.saved = report.Boot, time.Time{}
	}
	b.state.Seen = now.Unix()
	if now.Sub(b.saved) >= noteEvery {
		b.saved = now
		b.report("saving the last sign of life of the NAS", b.store.SaveSetting(stateSetting, b.state))
	}
	if now.Sub(b.cleaned) >= cleanEvery || b.added >= cleanAfter {
		b.cleaned, b.added = now, 0
		b.report("cleaning the log of the NAS", b.store.CleanLog(now.Add(-keepLines).UnixMicro(), now.Add(-keepStops).UnixMicro(), mostLines))
		b.report("cleaning the stops of the NAS", b.store.DeleteStops(now.Add(-keepStops).Unix()))
	}
	return now.Sub(time.Unix(b.state.Crash, 0)) < crashNews
}

func (b *Book) report(action string, err error) {
	if err != nil {
		b.log.Error(action, "error", err)
	}
}

// noteStop finds out when the NAS went down before it started again.
func (b *Book) noteStop(started time.Time) error {
	last, err := b.store.LastLogTime(started.UnixMicro())
	if err != nil {
		return err
	}
	stopped := time.UnixMicro(last)
	if seen := time.Unix(b.state.Seen, 0); seen.After(stopped) && seen.Before(started.Add(sameBoot)) {
		stopped = seen
	}
	if stopped.After(started) {
		stopped = started
	}
	lines, err := b.store.Log(store.LogQuery{
		From: stopped.Add(-shutdownTime).UnixMicro(), Before: started.UnixMicro(), Level: everything, Limit: stopLines,
	})
	if err != nil {
		return err
	}
	stop := store.Stop{StoppedAt: stopped.Unix(), BackAt: started.Unix()}
	for _, line := range lines {
		stop.Clean = stop.Clean || isShutdown(line)
	}
	if err := b.store.KeepLog(stopped.Add(-beforeStop).UnixMicro(), started.Add(afterStart).UnixMicro(), stopLines); err != nil {
		return err
	}
	if !stop.Clean {
		b.state.Crash = stop.BackAt
	}
	return b.store.SaveStop(stop)
}

// Lines returns a part of the log.
func (b *Book) Lines(query store.LogQuery) ([]store.LogLine, error) {
	return b.store.Log(query)
}

// Stop is a time without the NAS, with what the log says about the reason.
type Stop struct {
	store.Stop
	Signs []Sign `json:"signs"`
}

// Stops returns the latest ones first.
func (b *Book) Stops() ([]Stop, error) {
	known, err := b.store.Stops(mostStops)
	if err != nil {
		return nil, err
	}
	stops := make([]Stop, len(known))
	for index, stop := range known {
		stops[index] = Stop{stop, []Sign{}}
		if stop.Clean {
			continue
		}
		lines, err := b.store.Log(store.LogQuery{
			From: time.Unix(stop.StoppedAt, 0).Add(-beforeStop).UnixMicro(), Before: time.Unix(stop.BackAt, 0).UnixMicro(),
			Level: everything, Limit: stopLines,
		})
		if err != nil {
			return nil, err
		}
		stops[index].Signs = findSigns(lines)
	}
	return stops, nil
}

// Forget starts over for another NAS.
func (b *Book) Forget() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.state = state{}
	if err := b.store.DeleteSetting(stateSetting); err != nil {
		return err
	}
	return b.store.ForgetLog()
}
