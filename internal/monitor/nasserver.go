package monitor

import (
	"context"
	"errors"
	"slices"
	"strconv"

	"github.com/Mati-l33t/magirack/internal/nas"
	"github.com/Mati-l33t/magirack/internal/store"
)

// NASDevice is a NAS or a Docker server to watch.
type NASDevice struct {
	ID     int
	Kind   store.NASKind
	Client nas.Client
}

// source names the server in findings and in the history. The first NAS has no
// number there, because it was once the only one.
func (d NASDevice) source() string {
	switch {
	case d.Kind == store.KindDocker:
		return SourceDocker + strconv.Itoa(d.ID)
	case d.ID == 0:
		return SourceNAS
	default:
		return SourceNAS + "/" + strconv.Itoa(d.ID)
	}
}

// name is what the owner calls such a server.
func (d NASDevice) name() string {
	if d.Kind == store.KindDocker {
		return "Docker server"
	}
	return "NAS"
}

// NASServer is one of several NAS or Docker servers. They tell the same about themselves.
type NASServer struct {
	ID int `json:"id"`
	// Sign is the name that the owner chose for the rack, or empty.
	Sign string `json:"sign"`
	// Control tells whether containers and machines may be started and stopped.
	Control bool `json:"control"`
	NAS

	kind store.NASKind
}

// Source names the server in findings and in the history.
func (n NASServer) Source() string {
	return NASDevice{ID: n.ID, Kind: n.kind}.source()
}

// page is the address of the server inside the app.
func (n NASServer) page() string {
	switch {
	case n.kind == store.KindDocker:
		return "/" + n.Source()
	case n.ID == 0:
		return pageNAS
	default:
		return pageNAS + "/" + strconv.Itoa(n.ID)
	}
}

// ErrUnknownNAS is for a NAS or a Docker server that is not connected.
var ErrUnknownNAS = errors.New("this server is not connected")

// ConnectNAS starts watching a NAS or a Docker server. It replaces the
// connection with the same number.
func (s *Service) ConnectNAS(device NASDevice) {
	s.connecting.Lock()
	defer s.connecting.Unlock()
	watcher := newNASWatcher(device, s.icons, s.images, s.log)
	if device.Kind == store.KindNAS {
		watcher.logbook = s.nasLog
	}
	if before := s.replaceNAS(device.ID, watcher); before != nil {
		before.close()
	}
	watcher.start()
	s.refresh()
}

// DisconnectNAS stops watching a NAS or a Docker server.
func (s *Service) DisconnectNAS(id int) {
	s.connecting.Lock()
	defer s.connecting.Unlock()
	if before := s.replaceNAS(id, nil); before != nil {
		before.close()
	}
	s.refresh()
}

// replaceNAS returns the watcher that was there before, or nil.
func (s *Service) replaceNAS(id int, watcher *nasWatcher) (before *nasWatcher) {
	s.mu.Lock()
	defer s.mu.Unlock()
	watchers := []*nasWatcher{}
	for _, entry := range s.nas {
		if entry.device.ID == id {
			before = entry
		} else {
			watchers = append(watchers, entry)
		}
	}
	if watcher != nil {
		watchers = append(watchers, watcher)
	}
	slices.SortFunc(watchers, func(a, b *nasWatcher) int { return a.device.ID - b.device.ID })
	s.nas = watchers
	return before
}

func (s *Service) watchingNAS() []*nasWatcher {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.nas
}

func (s *Service) nasWatcher(id int) *nasWatcher {
	for _, watcher := range s.watchingNAS() {
		if watcher.device.ID == id {
			return watcher
		}
	}
	return nil
}

// NAS returns the state of a NAS or a Docker server, or nil when it is not connected.
func (s *Service) NAS(id int) *NAS {
	if watcher := s.nasWatcher(id); watcher != nil {
		return watcher.current()
	}
	return nil
}

// NASAppLog returns the latest lines of an app or a container, the newest one last.
func (s *Service) NASAppLog(ctx context.Context, id int, name string) ([]nas.LogLine, error) {
	if watcher := s.nasWatcher(id); watcher != nil {
		return watcher.appLog(ctx, name)
	}
	return nil, ErrUnknownNAS
}

// NASBackups lists the backups on a server that keeps them.
func (s *Service) NASBackups(ctx context.Context, id int) (nas.BackupList, error) {
	if watcher := s.nasWatcher(id); watcher != nil {
		return watcher.backups(ctx)
	}
	return nas.BackupList{}, ErrUnknownNAS
}

// HasItem tells whether a container or machine is on its server.
func (s *Service) HasItem(item store.NASItem) bool {
	return s.NAS(item.Server).has(item)
}

// nasStates describes the servers of a kind without what the owner added.
func nasStates(watchers []*nasWatcher, kind store.NASKind) []NASServer {
	states := []NASServer{}
	for _, watcher := range watchers {
		// A server that was only just added or is about to go has no state.
		if state := watcher.current(); state != nil && watcher.device.Kind == kind {
			states = append(states, NASServer{ID: watcher.device.ID, NAS: *state, kind: kind})
		}
	}
	return states
}

// customizeNAS needs the lock to be held.
func (s *Service) customizeNAS(kind store.NASKind) []NASServer {
	states := nasStates(s.nas, kind)
	for index := range states {
		state := &states[index]
		state.Sign, state.Control = s.signs.NAS[state.ID], s.control.NAS[state.ID]
		state.NAS = *state.customize(state.ID, s.profiles)
	}
	return states
}
