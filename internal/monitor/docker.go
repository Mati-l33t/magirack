package monitor

import (
	"errors"
	"slices"
	"strconv"

	"github.com/Mati-l33t/magirack/internal/nas"
	"github.com/Mati-l33t/magirack/internal/store"
)

// Docker is a server with containers next to the NAS. It tells the same about itself.
type Docker struct {
	ID int `json:"id"`
	// Sign is the name that the owner chose for the rack, or empty.
	Sign string `json:"sign"`
	// Control tells whether containers may be started and stopped.
	Control bool `json:"control"`
	NAS
}

// Source names the server in findings and in the history.
func (d Docker) Source() string {
	return dockerSource(d.ID)
}

func (d Docker) page() string {
	return "/" + d.Source()
}

func dockerSource(id int) string {
	return SourceDocker + strconv.Itoa(id)
}

// ErrUnknownDocker is for a Docker server that is not connected.
var ErrUnknownDocker = errors.New("this Docker server is not connected")

type dockerWatcher struct {
	*nasWatcher
	id int
}

// ConnectDocker starts watching a Docker server. It replaces the connection with the same number.
func (s *Service) ConnectDocker(id int, client nas.Client) {
	s.connecting.Lock()
	defer s.connecting.Unlock()
	watcher := newNASWatcher("Docker server", dockerSource(id), s.icons, s.images, s.log)
	if before := s.replaceDocker(id, &dockerWatcher{watcher, id}); before != nil {
		before.connect(nil)
	}
	watcher.connect(client)
	s.refresh()
}

// DisconnectDocker stops watching a Docker server.
func (s *Service) DisconnectDocker(id int) {
	s.connecting.Lock()
	defer s.connecting.Unlock()
	if before := s.replaceDocker(id, nil); before != nil {
		before.connect(nil)
	}
	s.refresh()
}

// replaceDocker returns the watcher that was there before, or nil.
func (s *Service) replaceDocker(id int, watcher *dockerWatcher) (before *dockerWatcher) {
	s.mu.Lock()
	defer s.mu.Unlock()
	watchers := []*dockerWatcher{}
	for _, entry := range s.dockers {
		if entry.id == id {
			before = entry
		} else {
			watchers = append(watchers, entry)
		}
	}
	if watcher != nil {
		watchers = append(watchers, watcher)
	}
	slices.SortFunc(watchers, func(a, b *dockerWatcher) int { return a.id - b.id })
	s.dockers = watchers
	return before
}

func (s *Service) watchingDockers() []*dockerWatcher {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.dockers
}

// Docker returns the state of a Docker server, or nil when it is not connected.
func (s *Service) Docker(id int) *NAS {
	for _, watcher := range s.watchingDockers() {
		if watcher.id == id {
			return watcher.current()
		}
	}
	return nil
}

// HasItem tells whether a container or machine is on its server.
func (s *Service) HasItem(item store.NASItem) bool {
	if item.Server == 0 {
		return s.NAS().has(item)
	}
	return s.Docker(item.Server).has(item)
}

// dockerStates describes the servers without what the owner added.
func dockerStates(watchers []*dockerWatcher) []Docker {
	states := []Docker{}
	for _, watcher := range watchers {
		// A server that was only just added or is about to go has no state.
		if state := watcher.current(); state != nil {
			states = append(states, Docker{ID: watcher.id, NAS: *state})
		}
	}
	return states
}

// customizeDockers needs the lock to be held.
func (s *Service) customizeDockers() []Docker {
	states := dockerStates(s.dockers)
	for index := range states {
		state := &states[index]
		state.Sign, state.Control = s.signs.Dockers[state.ID], s.control.Dockers[state.ID]
		state.NAS = *state.customize(state.ID, s.profiles)
	}
	return states
}
