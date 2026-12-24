package monitor

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

const (
	firstRetry   = 2 * time.Second
	longestRetry = 30 * time.Second
)

// follower keeps the latest state of one device next to the Proxmox server.
type follower[T any] struct {
	// name is what the device is called in the log.
	name string
	// problem returns the field that tells why there is no fresh data.
	problem func(*T) **Problem
	// describe turns an error into a sentence for the owner.
	describe func(error) string
	log      *slog.Logger
	stop     func()

	mu       sync.Mutex
	latest   *T
	failures int
}

// follow replaces the device. The watch function runs again whenever it
// returns, until the context ends. Callers take turns.
func (f *follower[T]) follow(empty *T, watch func(context.Context) error) {
	f.disconnect()
	f.mu.Lock()
	f.latest = empty
	f.mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		f.repeat(ctx, watch)
	}()
	f.stop = func() {
		cancel()
		<-finished
	}
}

func (f *follower[T]) disconnect() {
	if f.stop != nil {
		f.stop()
	}
	f.stop = nil
	f.mu.Lock()
	defer f.mu.Unlock()
	f.latest, f.failures = nil, 0
}

func (f *follower[T]) repeat(ctx context.Context, watch func(context.Context) error) {
	wait := firstRetry
	for {
		started := time.Now()
		err := watch(ctx)
		if ctx.Err() != nil {
			return
		}
		f.fail(err)
		if time.Since(started) > longestRetry {
			wait = firstRetry
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = min(wait*2, longestRetry)
	}
}

// current returns nil when no device is connected. The result is never modified.
func (f *follower[T]) current() *T {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.latest
}

func (f *follower[T]) receive(state *T) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if *f.problem(f.latest) != nil {
		f.log.Info(f.name + " is reachable again")
	}
	f.latest, f.failures = state, 0
}

func (f *follower[T]) fail(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failures++
	if f.failures < failuresBeforeProblem {
		return
	}
	problem := Problem{Since: now()}
	if known := *f.problem(f.latest); known != nil {
		problem = *known
	}
	title := f.describe(err)
	if problem.Title == title {
		return
	}
	problem.Title = title
	f.log.Error("no data from "+f.name, "error", err)
	changed := *f.latest
	*f.problem(&changed) = &problem
	f.latest = &changed
}
