package auth

import (
	"net/netip"
	"sync"
	"time"
)

const (
	freeAttempts  = 5
	shortestPause = 30 * time.Second
	longestPause  = 15 * time.Minute
	forgetAfter   = time.Hour
)

type attempts struct {
	failures int
	last     time.Time
	until    time.Time
}

// throttle slows down guessing. After a few failures from one address, every
// further failure doubles the pause.
type throttle struct {
	mu        sync.Mutex
	addresses map[string]*attempts
	now       func() time.Time
}

func newThrottle() *throttle {
	return &throttle{addresses: map[string]*attempts{}, now: time.Now}
}

// origin is what counts as one address. With IPv6 a single connection has a
// whole /64 network, and could take another address for every attempt.
func origin(address string) string {
	parsed, err := netip.ParseAddr(address)
	if err != nil || parsed.Is4() {
		return address
	}
	network, err := parsed.WithZone("").Prefix(64)
	if err != nil {
		return address
	}
	return network.String()
}

// wait returns how long the address has to wait before the next attempt.
func (t *throttle) wait(address string) time.Duration {
	t.mu.Lock()
	defer t.mu.Unlock()
	entry := t.addresses[origin(address)]
	if entry == nil {
		return 0
	}
	return max(0, entry.until.Sub(t.now()))
}

func (t *throttle) fail(address string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now()
	for key, entry := range t.addresses {
		if now.Sub(entry.last) > forgetAfter {
			delete(t.addresses, key)
		}
	}
	address = origin(address)
	entry := t.addresses[address]
	if entry == nil {
		entry = &attempts{}
		t.addresses[address] = entry
	}
	entry.failures++
	entry.last = now
	if extra := entry.failures - freeAttempts; extra >= 0 {
		entry.until = now.Add(min(longestPause, shortestPause<<min(extra, 10)))
	}
}

func (t *throttle) succeed(address string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.addresses, origin(address))
}
