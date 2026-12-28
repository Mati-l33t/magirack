package linuxnas

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/Mati-l33t/magirack/internal/linuxnas/linuxnastest"
	"github.com/Mati-l33t/magirack/internal/nas"
)

func TestAppLog(t *testing.T) {
	key, own := newSigner(t)
	_, host := newSigner(t)
	var opened atomic.Int32
	report := `{"program":` + strconv.Itoa(Program) + `,"containers":[{"id":"1","name":"web","state":"running"},` +
		`{"id":"2","name":"quiet","state":"running"},{"id":"3","name":"syslog","state":"running"}]}` + "\n"
	server := linuxnastest.Server{
		Host:    host,
		Accepts: func(account, key string) bool { return account == reportUser && key == authorized(own) },
		Answer: func(_, input string) string {
			switch strings.TrimSpace(input) {
			case "":
				return report
			case `{"log":"web"}`:
				opened.Add(1)
				return `{"time":"2026-12-25T10:00:00.5Z","text":"\u001b[32mstarted\u001b[0m"}` + "\n" + `{"time":"2026-12-25T10:00:01.123456789Z","text":"[error] no route"}` + "\n"
			case `{"log":"syslog"}`:
				return `{"error":"configured logging driver does not support reading"}` + "\n"
			}
			return ""
		},
		Stays: func(input string) bool { return input == "" || strings.Contains(input, "web") },
	}
	client, err := New(Connection{Addresses: []string{server.Start(t, "127.0.0.1")}, HostKey: authorized(host)}, key)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.AppLog(t.Context(), "web"); !errors.Is(err, nas.ErrUnreachable) {
		t.Errorf("error = %v without a connection", err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	ready := make(chan struct{})
	var background sync.WaitGroup
	defer background.Wait()
	defer cancel()
	// The test server ends the reports at once, so the connection is held here.
	background.Go(func() {
		client.Watch(ctx, func(_ string, report nas.Report) {
			if !report.AppLogs {
				t.Error("a new program sends logs")
			}
			go close(ready)
			<-ctx.Done()
		})
	})
	<-ready

	for range 2 {
		lines, err := client.AppLog(ctx, "web")
		if err != nil || len(lines) != 2 {
			t.Fatalf("lines = %+v, %v", lines, err)
		}
		if first, second := lines[0], lines[1]; first.Text != "started" || first.Level != nas.LevelInfo || first.Time != 1798192800500000 ||
			second.Level != nas.LevelError {
			t.Errorf("lines = %+v", lines)
		}
	}
	if opened.Load() != 1 {
		t.Errorf("the log was opened %d times", opened.Load())
	}
	for _, name := range []string{"quiet", "unknown", `x"}`} {
		if lines, err := client.AppLog(ctx, name); err != nil || len(lines) != 0 {
			t.Errorf("log of %q = %+v, %v", name, lines, err)
		}
	}
	var refused nas.RefusedError
	if _, err := client.AppLog(ctx, "syslog"); !errors.As(err, &refused) || !strings.Contains(refused.Reason, "logging driver") {
		t.Errorf("error = %v", err)
	}
}
