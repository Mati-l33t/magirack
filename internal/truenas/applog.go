package truenas

import (
	"cmp"
	"context"
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Mati-l33t/magirack/internal/nas"
)

const (
	// firstLines are asked for when somebody opens the log of an app.
	firstLines = 1000
	mostLines  = 3000
	longestLog = 4000
	// The first lines are complete when nothing more came for a moment.
	logPause    = 250 * time.Millisecond
	logPatience = 4 * time.Second
	// logUnused is how long TrueNAS goes on sending lines that nobody asks for.
	logUnused = 30 * time.Second

	levelError   = 3
	levelWarning = 4
	levelNotice  = 5
	levelInfo    = 6
)

var (
	colors       = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)
	errorWords   = regexp.MustCompile(`(?i:\blevel"?[=:] ?"?(error|fatal|panic|critical)|\[(error|fatal|crit|critical|emerg|alert)\])|\b(ERROR|FATAL|CRITICAL|PANIC)\b`)
	warningWords = regexp.MustCompile(`(?i:\blevel"?[=:] ?"?warn|\[warn(ing)?\])|\bWARN(ING)?\b`)
)

// workload is one container of an app.
type workload struct {
	ID      string `json:"id"`
	Service string `json:"service_name"`
	Image   string `json:"image"`
	State   string `json:"state"`
}

// appLogs follows the logs of apps while somebody looks at them.
type appLogs struct {
	api *session

	mu   sync.Mutex
	open map[string]*appLog
}

type appLog struct {
	used time.Time
	// arrived is when the last line came.
	arrived    time.Time
	lines      []nas.LogLine
	containers map[string]*containerLog
}

type containerLog struct {
	collection   string
	subscription string
	// last is the time of the newest line, in microseconds.
	last  int64
	ended bool
}

func newAppLogs(api *session) *appLogs {
	return &appLogs{api: api, open: map[string]*appLog{}}
}

// read returns the latest lines of an app, the newest one last.
func (l *appLogs) read(ctx context.Context, name string, workloads []workload) ([]nas.LogLine, error) {
	l.mu.Lock()
	log := l.open[name]
	if log == nil {
		log = &appLog{containers: map[string]*containerLog{}}
		l.open[name] = log
	}
	log.used = time.Now()
	var missing []workload
	for _, entry := range workloads {
		known := log.containers[entry.ID]
		if known == nil || known.ended && entry.State == "running" {
			missing = append(missing, entry)
			log.containers[entry.ID] = &containerLog{}
			if known != nil {
				log.containers[entry.ID].last = known.last
			}
		}
	}
	l.mu.Unlock()

	for _, entry := range missing {
		if err := l.follow(ctx, name, log, entry); err != nil {
			return nil, err
		}
	}
	if len(missing) > 0 {
		l.settle(ctx, log)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	lines := slices.Clone(log.lines)
	// Several containers send their first lines one after the other.
	slices.SortStableFunc(lines, func(a, b nas.LogLine) int { return cmp.Compare(a.Time, b.Time) })
	return lines, nil
}

// follow subscribes to the log of one container.
func (l *appLogs) follow(ctx context.Context, name string, log *appLog, entry workload) error {
	options, err := json.Marshal(map[string]any{"app_name": name, "container_id": entry.ID, "tail_lines": firstLines})
	if err != nil {
		return err
	}
	l.mu.Lock()
	container := log.containers[entry.ID]
	container.collection = "app.container_log_follow:" + string(options)
	// Lines from before come again after a new start of the container.
	known := container.last
	l.mu.Unlock()

	l.api.listen(container.collection, listener{
		receive: func(fields json.RawMessage) {
			line, valid := readLine(fields, entry.Service)
			if !valid || line.Time <= known {
				return
			}
			l.mu.Lock()
			defer l.mu.Unlock()
			container.last, log.arrived = line.Time, time.Now()
			if log.lines = append(log.lines, line); len(log.lines) > mostLines+firstLines {
				log.lines = slices.Clone(log.lines[firstLines:])
			}
		},
		ended: func() {
			l.mu.Lock()
			defer l.mu.Unlock()
			container.ended = true
		},
	})
	var subscription string
	err = l.api.call(ctx, &subscription, "core.subscribe", container.collection)
	l.mu.Lock()
	defer l.mu.Unlock()
	container.subscription = subscription
	if err != nil {
		container.ended = true
		l.api.ignore(container.collection)
	}
	return gone(err)
}

// settle waits for the first lines.
func (l *appLogs) settle(ctx context.Context, log *appLog) {
	started := time.Now()
	for time.Since(started) < logPatience {
		select {
		case <-ctx.Done():
			return
		case <-l.api.ended:
			return
		case <-time.After(logPause):
		}
		l.mu.Lock()
		quiet := time.Since(log.arrived) >= logPause && (len(log.lines) > 0 || time.Since(started) > 4*logPause)
		l.mu.Unlock()
		if quiet {
			return
		}
	}
}

// tidy ends what nobody looks at any more, until the context ends.
func (l *appLogs) tidy(ctx context.Context) {
	tick := time.NewTicker(logUnused / 3)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			l.closeUnused(ctx, time.Now().Add(-logUnused))
		}
	}
}

func (l *appLogs) closeUnused(ctx context.Context, before time.Time) {
	l.mu.Lock()
	var unused []containerLog
	maps.DeleteFunc(l.open, func(_ string, log *appLog) bool {
		if log.used.After(before) {
			return false
		}
		for _, container := range log.containers {
			unused = append(unused, *container)
		}
		return true
	})
	l.mu.Unlock()
	for _, container := range unused {
		l.api.ignore(container.collection)
		if !container.ended {
			l.api.call(ctx, nil, "core.unsubscribe", container.subscription)
		}
	}
}

// readLine returns false for empty lines.
func readLine(fields json.RawMessage, source string) (nas.LogLine, bool) {
	var entry struct {
		Text string `json:"data"`
		Time string `json:"timestamp"`
	}
	if err := decode(fields, &entry); err != nil {
		return nas.LogLine{}, false
	}
	written, err := time.Parse("2006-01-02 15:04:05Z07:00", strings.Replace(entry.Time, "T", " ", 1))
	if err != nil {
		written = time.Now()
	}
	text := strings.TrimRight(colors.ReplaceAllString(strings.ToValidUTF8(entry.Text, ""), ""), " \r\n\t")
	if len(text) > longestLog {
		text = strings.ToValidUTF8(text[:longestLog], "") + "…"
	}
	return nas.LogLine{Time: written.UnixMicro(), Level: levelOf(text), Source: source, Text: text}, strings.TrimSpace(text) != ""
}

// levelOf guesses how serious a line is, because Docker does not know it.
func levelOf(text string) int {
	switch {
	case errorWords.MatchString(text):
		return levelError
	case warningWords.MatchString(text):
		return levelWarning
	default:
		return levelInfo
	}
}
