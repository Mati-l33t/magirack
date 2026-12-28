package nas

import (
	"cmp"
	"context"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	// TailStart is how many lines are asked for when somebody opens the log of an app.
	TailStart = 1000
	// TailUnused is how long to go on following a log that nobody looks at.
	TailUnused = 30 * time.Second

	longestTail = 4000
	longestLine = 4000
	// The first lines are complete when nothing more came for a moment.
	tailPause    = 250 * time.Millisecond
	tailPatience = 4 * time.Second
)

var (
	colors       = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)
	errorWords   = regexp.MustCompile(`(?i:\blevel"?[=:] ?"?(error|fatal|panic|critical)|\[(error|fatal|crit|critical|emerg|alert)\])|\b(ERROR|FATAL|CRITICAL|PANIC)\b`)
	warningWords = regexp.MustCompile(`(?i:\blevel"?[=:] ?"?warn|\[warn(ing)?\])|\bWARN(ING)?\b`)
)

// AppLine is a line that an app has written. It is false for an empty one.
func AppLine(written time.Time, source, text string) (LogLine, bool) {
	text = strings.TrimRight(colors.ReplaceAllString(strings.ToValidUTF8(text, ""), ""), " \r\n\t")
	if len(text) > longestLine {
		text = strings.ToValidUTF8(text[:longestLine], "") + "…"
	}
	return LogLine{Time: written.UnixMicro(), Level: levelOf(text), Source: source, Text: text}, strings.TrimSpace(text) != ""
}

// levelOf guesses how serious a line is, because Docker does not know it.
func levelOf(text string) int {
	switch {
	case errorWords.MatchString(text):
		return LevelError
	case warningWords.MatchString(text):
		return LevelWarning
	default:
		return LevelInfo
	}
}

// Tail keeps the latest lines of a log while somebody looks at it.
type Tail struct {
	mu    sync.Mutex
	lines []LogLine
	// arrived is when the last line came.
	arrived time.Time
}

func (t *Tail) Add(line LogLine) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.arrived = time.Now()
	if t.lines = append(t.lines, line); len(t.lines) > longestTail {
		t.lines = slices.Clone(t.lines[TailStart:])
	}
}

// Lines returns the newest line last.
func (t *Tail) Lines() []LogLine {
	t.mu.Lock()
	defer t.mu.Unlock()
	lines := slices.Clone(t.lines)
	// Several containers send their first lines one after the other.
	slices.SortStableFunc(lines, func(a, b LogLine) int { return cmp.Compare(a.Time, b.Time) })
	return lines
}

// Settle waits for the first lines, at the longest until the log has ended.
func (t *Tail) Settle(ctx context.Context, ended <-chan struct{}) {
	started := time.Now()
	for time.Since(started) < tailPatience {
		select {
		case <-ctx.Done():
			return
		case <-ended:
			return
		case <-time.After(tailPause):
		}
		t.mu.Lock()
		quiet := time.Since(t.arrived) >= tailPause && (len(t.lines) > 0 || time.Since(started) > 4*tailPause)
		t.mu.Unlock()
		if quiet {
			return
		}
	}
}
