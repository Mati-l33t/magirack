// Package logbook keeps the system log of every NAS where a freeze of the NAS
// cannot take it away, and notices when one went down without a shutdown.
package logbook

import (
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Mati-l33t/magirack/internal/nas"
	"github.com/Mati-l33t/magirack/internal/store"
)

const (
	// stateSetting is followed by the number of the NAS.
	stateSetting = "nas-boot/"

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

// Book keeps the logs of all NAS. Each has a part of its own, by its number.
type Book struct {
	store *store.Store
	log   *slog.Logger
	now   func() time.Time

	mu    sync.Mutex
	parts map[int]*part
}

type part struct {
	server  int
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

func New(database *store.Store, log *slog.Logger) *Book {
	return &Book{store: database, log: log, now: time.Now, parts: map[int]*part{}}
}

func settingOf(server int) string {
	return stateSetting + strconv.Itoa(server)
}

// part needs the lock to be held.
func (b *Book) part(server int) *part {
	if known := b.parts[server]; known != nil {
		return known
	}
	added := &part{server: server}
	_, err := b.store.Setting(settingOf(server), &added.state)
	b.report("reading the last sign of life of a NAS", err)
	b.parts[server] = added
	return added
}

// Receive adds what a report of a NAS brings. It returns true for a day after
// the NAS went down without a shutdown.
func (b *Book) Receive(server int, report nas.Report) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	part := b.part(server)
	received := newest(report.Log)
	lines := make([]store.LogLine, len(received))
	for index, line := range received {
		lines[index] = store.LogLine{Time: line.Time, Level: line.Level, Source: cut(line.Source, longestSource), Text: cut(line.Text, longestText)}
	}
	part.added += len(lines)
	b.report("saving the log of a NAS", b.store.SaveLog(server, lines))

	now := b.now()
	if report.Boot != "" && report.Boot != part.state.Boot {
		if part.state.Boot != "" {
			b.report("saving a stop of a NAS", b.noteStop(part, now.Add(-time.Duration(report.Uptime*float64(time.Second)))))
		}
		part.state.Boot, part.saved = report.Boot, time.Time{}
	}
	part.state.Seen = now.Unix()
	if now.Sub(part.saved) >= noteEvery {
		part.saved = now
		b.report("saving the last sign of life of a NAS", b.store.SaveSetting(settingOf(server), part.state))
	}
	if now.Sub(part.cleaned) >= cleanEvery || part.added >= cleanAfter {
		part.cleaned, part.added = now, 0
		b.report("cleaning the log of a NAS", b.store.CleanLog(server, now.Add(-keepLines).UnixMicro(), now.Add(-keepStops).UnixMicro(), mostLines))
		b.report("cleaning the stops of a NAS", b.store.DeleteStops(server, now.Add(-keepStops).Unix()))
	}
	return now.Sub(time.Unix(part.state.Crash, 0)) < crashNews
}

func (b *Book) report(action string, err error) {
	if err != nil {
		b.log.Error(action, "error", err)
	}
}

// noteStop finds out when a NAS went down before it started again.
func (b *Book) noteStop(part *part, started time.Time) error {
	last, err := b.store.LastLogTime(part.server, started.UnixMicro())
	if err != nil {
		return err
	}
	stopped := time.UnixMicro(last)
	if seen := time.Unix(part.state.Seen, 0); seen.After(stopped) && seen.Before(started.Add(sameBoot)) {
		stopped = seen
	}
	if stopped.After(started) {
		stopped = started
	}
	lines, err := b.store.Log(part.server, store.LogQuery{
		From: stopped.Add(-shutdownTime).UnixMicro(), Before: started.UnixMicro(), Level: everything, Limit: stopLines,
	})
	if err != nil {
		return err
	}
	stop := store.Stop{StoppedAt: stopped.Unix(), BackAt: started.Unix()}
	for _, line := range lines {
		stop.Clean = stop.Clean || isShutdown(line)
	}
	if err := b.store.KeepLog(part.server, stopped.Add(-beforeStop).UnixMicro(), started.Add(afterStart).UnixMicro(), stopLines); err != nil {
		return err
	}
	if !stop.Clean {
		part.state.Crash = stop.BackAt
	}
	return b.store.SaveStop(part.server, stop)
}

// Lines returns some lines of the log of a NAS.
func (b *Book) Lines(server int, query store.LogQuery) ([]store.LogLine, error) {
	return b.store.Log(server, query)
}

// Stop is a time without a NAS, with what the log says about the reason.
type Stop struct {
	store.Stop
	Signs []Sign `json:"signs"`
}

// Stops returns the latest ones first.
func (b *Book) Stops(server int) ([]Stop, error) {
	known, err := b.store.Stops(server, mostStops)
	if err != nil {
		return nil, err
	}
	stops := make([]Stop, len(known))
	for index, stop := range known {
		stops[index] = Stop{stop, []Sign{}}
		if stop.Clean {
			continue
		}
		lines, err := b.store.Log(server, store.LogQuery{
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

// Forget deletes everything about a NAS that is not connected any more.
func (b *Book) Forget(server int) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.parts, server)
	if err := b.store.DeleteSetting(settingOf(server)); err != nil {
		return err
	}
	return b.store.ForgetLog(server)
}
