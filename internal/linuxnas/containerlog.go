package linuxnas

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/Mati-l33t/magirack/internal/nas"
)

const (
	// mostLogs is how many logs are followed at the same time. SSH servers
	// usually allow ten sessions, and one of them is for the reports.
	mostLogs = 6
	// A log that ended is asked for again after a pause, which is longer when
	// Docker did not want to send it.
	logRestart = 3 * time.Second
	logRefused = 30 * time.Second
	maxLogLine = 1 << 20
)

// containerLogs follows the logs of containers while somebody looks at them.
type containerLogs struct {
	client *ssh.Client

	mu         sync.Mutex
	closed     bool
	containers map[string]nas.Container
	open       map[string]*containerLog
}

type containerLog struct {
	nas.Tail
	// id tells whether the name still belongs to the same container.
	id   string
	used time.Time
	// tidy closes the log when nobody asked for it in a while.
	tidy *time.Timer

	// The rest is about the last session.
	stop    context.CancelFunc
	ended   chan struct{}
	endedAt time.Time
	failure error
	last    int64
}

func newContainerLogs(client *ssh.Client) *containerLogs {
	return &containerLogs{client: client, containers: map[string]nas.Container{}, open: map[string]*containerLog{}}
}

// know remembers which containers there are.
func (l *containerLogs) know(report nas.Report) {
	l.mu.Lock()
	defer l.mu.Unlock()
	clear(l.containers)
	for _, container := range report.Containers {
		l.containers[container.Name] = container
	}
}

// read returns the latest lines of a container, the newest one last.
func (l *containerLogs) read(ctx context.Context, name string) ([]nas.LogLine, error) {
	log, ended := l.follow(name)
	if log == nil {
		return []nas.LogLine{}, nil
	}
	lines := log.Lines()
	if len(lines) == 0 {
		log.Settle(ctx, ended)
		lines = log.Lines()
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(lines) == 0 && log.failure != nil {
		return nil, log.failure
	}
	return lines, nil
}

// follow returns the log of a container and makes sure that new lines arrive.
// The channel closes when no more do. The log of an unknown container is nil.
func (l *containerLogs) follow(name string) (*containerLog, <-chan struct{}) {
	l.mu.Lock()
	defer l.mu.Unlock()
	container, found := l.containers[name]
	if !found || l.closed {
		return nil, nil
	}
	log := l.open[name]
	if log != nil && log.id != container.ID {
		l.drop(name)
		log = nil
	}
	if log == nil {
		if len(l.open) >= mostLogs {
			l.dropOldest()
		}
		log = &containerLog{id: container.ID}
		log.tidy = time.AfterFunc(nas.TailUnused, func() { l.dropUnused(name, log) })
		l.open[name] = log
	}
	log.used = time.Now()
	log.tidy.Reset(nas.TailUnused)
	if log.needsSession(container.State == "running") {
		ctx, stop := context.WithCancel(context.Background())
		log.stop, log.ended, log.endedAt, log.failure = stop, make(chan struct{}), time.Time{}, nil
		go l.run(ctx, log, name, log.last)
	}
	return log, log.ended
}

func (log *containerLog) needsSession(running bool) bool {
	if log.ended == nil {
		return true
	}
	if log.endedAt.IsZero() {
		return false
	}
	pause := logRestart
	if log.failure != nil {
		pause = logRefused
	}
	return running && time.Since(log.endedAt) > pause
}

// run follows a log until the container stops or the context ends. Lines up to
// the time of the last one are known from before.
func (l *containerLogs) run(ctx context.Context, log *containerLog, name string, known int64) {
	err := l.receive(ctx, name, func(line nas.LogLine) {
		if line.Time <= known {
			return
		}
		log.Add(line)
		l.mu.Lock()
		defer l.mu.Unlock()
		log.last = max(log.last, line.Time)
	})
	l.mu.Lock()
	defer l.mu.Unlock()
	log.stop()
	log.endedAt, log.failure = time.Now(), err
	close(log.ended)
}

// receive asks the program for the log of a container.
func (l *containerLogs) receive(ctx context.Context, name string, add func(line nas.LogLine)) error {
	session, err := l.client.NewSession()
	if err != nil {
		return fmt.Errorf("%w: %w", nas.ErrUnreachable, err)
	}
	defer session.Close()
	defer context.AfterFunc(ctx, func() { session.Close() })()
	// The program ends as soon as its input does, so this one stays open.
	input, err := session.StdinPipe()
	if err != nil {
		return err
	}
	output, err := session.StdoutPipe()
	if err != nil {
		return err
	}
	if err := session.Start("log"); err != nil {
		return fmt.Errorf("%w: %w", nas.ErrReport, err)
	}
	if err := json.NewEncoder(input).Encode(map[string]string{"log": name}); err != nil {
		return fmt.Errorf("%w: %w", nas.ErrReport, err)
	}
	lines := bufio.NewScanner(output)
	lines.Buffer(nil, maxLogLine)
	for lines.Scan() {
		var entry struct {
			Time  time.Time `json:"time"`
			Text  string    `json:"text"`
			Error string    `json:"error"`
		}
		if err := json.Unmarshal(lines.Bytes(), &entry); err != nil {
			continue
		}
		if entry.Error != "" {
			return nas.RefusedError{Reason: "Docker does not send this log: " + entry.Error}
		}
		if line, valid := nas.AppLine(entry.Time, "", entry.Text); valid {
			add(line)
		}
	}
	return nil
}

func (l *containerLogs) dropUnused(name string, log *containerLog) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.open[name] == log && time.Since(log.used) >= nas.TailUnused {
		l.drop(name)
	}
}

// dropOldest needs the lock to be held.
func (l *containerLogs) dropOldest() {
	oldest := ""
	for name, log := range l.open {
		if oldest == "" || log.used.Before(l.open[oldest].used) {
			oldest = name
		}
	}
	l.drop(oldest)
}

// drop needs the lock to be held.
func (l *containerLogs) drop(name string) {
	log := l.open[name]
	log.tidy.Stop()
	log.stop()
	delete(l.open, name)
}

// close ends every log, because the connection is gone.
func (l *containerLogs) close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.closed = true
	for name := range l.open {
		l.drop(name)
	}
}
