// Package monitor collects the state of all connected servers and devices and
// passes it on to the browsers.
package monitor

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Mati-l33t/magirack/internal/nas"
	"github.com/Mati-l33t/magirack/internal/nut"
	"github.com/Mati-l33t/magirack/internal/proxmox"
	"github.com/Mati-l33t/magirack/internal/sensors"
	"github.com/Mati-l33t/magirack/internal/snmp"
	"github.com/Mati-l33t/magirack/internal/store"
)

const (
	watchedInterval = 2 * time.Second
	idleInterval    = 10 * time.Second
	// patience is how long a slow server may hold up the others.
	patience         = 3 * time.Second
	liveWindow       = 5 * time.Minute
	subscriberBuffer = 16
)

var (
	ErrNotReady      = errors.New("there is no data from Proxmox yet")
	ErrUnknownServer = errors.New("there is no server with this name")
)

// Memory keeps what a server tells about itself for the next start.
type Memory interface {
	SaveProxmoxMembers(id int, identity string, members []proxmox.Member) error
	SaveSigns(signs store.Signs) error
}

// Observer gets every sample before the browsers do and may change what needs
// attention. It must not call the service.
type Observer func(sample *Sample)

// Devices are the devices to watch. Those that are not connected yet are nil.
type Devices struct {
	Proxmox []store.ProxmoxServer
	NAS     nas.Client
	// NASLog can be nil.
	NASLog NASLog
	// Images can be nil.
	Images ImageChecker
	// NASProfiles has what the owner added to containers and machines of the NAS.
	NASProfiles map[store.NASItem]store.Profile
	// Dockers are the servers with containers by their number.
	Dockers  map[int]nas.Client
	Firewall *snmp.Connection
	// FirewallReports is true when the firewall also sends reports.
	FirewallReports bool
	Switch          *snmp.Connection
	UPS             *nut.Connection
}

// Service watches everything that is connected.
type Service struct {
	log      *slog.Logger
	memory   Memory
	sensors  sensors.Reader
	icons    IconFinder
	images   ImageChecker
	nas      *nasWatcher
	firewall *firewallWatcher
	network  *switchWatcher
	ups      *upsWatcher
	wake     chan struct{}
	stop     func()

	// connecting lets callers that change a connection take turns.
	connecting sync.Mutex

	profiles  *Profiles
	observers []Observer

	mu       sync.Mutex
	monitors []*Monitor
	dockers  []*dockerWatcher
	signs    store.Signs
	control  Control
	rules    Rules
	// raised holds what needed attention in the last sample.
	raised      map[string]bool
	history     []Sample
	problem     *Problem
	subscribers map[chan []byte]struct{}
}

// Profiles holds the custom names and links in memory.
type Profiles struct {
	mu    sync.Mutex
	byKey map[store.GuestKey]store.Profile
	onNAS map[store.NASItem]store.Profile
}

func (p *Profiles) get(key store.GuestKey) store.Profile {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.byKey[key]
}

func (p *Profiles) set(key store.GuestKey, profile store.Profile) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.byKey[key] = profile
}

func (p *Profiles) getNAS(item store.NASItem) store.Profile {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.onNAS[item]
}

func (p *Profiles) setNAS(item store.NASItem, profile store.Profile) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.onNAS == nil {
		p.onNAS = map[store.NASItem]store.Profile{}
	}
	p.onNAS[item] = profile
}

// Control tells what the owner allows beyond reading.
type Control struct {
	NAS bool
	// Dockers are the Docker servers by their number.
	Dockers map[int]bool
	// Servers are the Proxmox servers by the number of their connection.
	Servers map[int]HostControl
}

// NewService starts watching.
func NewService(devices Devices, icons IconFinder, reader sensors.Reader, profiles map[store.GuestKey]store.Profile, signs store.Signs, memory Memory, log *slog.Logger, observers ...Observer) (*Service, error) {
	service := &Service{
		log: log, memory: memory, sensors: reader, profiles: &Profiles{byKey: profiles, onNAS: devices.NASProfiles}, signs: signs,
		observers: observers, rules: DefaultRules,
		icons: icons, images: devices.Images,
		nas: newNASWatcher("NAS", SourceNAS, icons, devices.Images, log), firewall: newFirewallWatcher(log), network: newSwitchWatcher(log), ups: newUPSWatcher(log),
		wake: make(chan struct{}, 1), subscribers: map[chan []byte]struct{}{},
	}
	for _, server := range devices.Proxmox {
		if server.Connection == nil {
			continue
		}
		if err := service.Connect(server); err != nil {
			return nil, err
		}
	}
	service.nas.logbook = devices.NASLog
	service.nas.connect(devices.NAS)
	for id, client := range devices.Dockers {
		service.ConnectDocker(id, client)
	}
	service.firewall.connect(devices.Firewall)
	service.firewall.reports.reset(devices.Firewall != nil && devices.FirewallReports)
	service.network.connect(devices.Switch)
	service.ups.connect(devices.UPS)

	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		service.run(ctx)
	}()
	service.stop = func() {
		cancel()
		<-finished
	}
	return service, nil
}

// Close stops watching.
func (s *Service) Close() {
	s.connecting.Lock()
	defer s.connecting.Unlock()
	s.stop()
	s.nas.disconnect()
	for _, watcher := range s.watchingDockers() {
		watcher.disconnect()
	}
	s.firewall.disconnect()
	s.network.disconnect()
	s.ups.disconnect()
	for _, monitor := range s.watching() {
		monitor.close()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.monitors, s.dockers = nil, nil
	s.dropAll()
}

// ConnectNAS replaces the NAS. A nil client disconnects.
func (s *Service) ConnectNAS(client nas.Client) {
	s.connecting.Lock()
	defer s.connecting.Unlock()
	s.nas.connect(client)
	s.refresh()
}

// NASAppLog returns the latest lines of an app on the NAS, the newest one last.
func (s *Service) NASAppLog(ctx context.Context, name string) ([]nas.LogLine, error) {
	return s.nas.appLog(ctx, name)
}

// NAS returns nil when no NAS is connected.
func (s *Service) NAS() *NAS {
	return s.nas.current()
}

// ConnectFirewall replaces the pfSense firewall. Without a connection it disconnects.
func (s *Service) ConnectFirewall(connection *snmp.Connection) {
	s.connecting.Lock()
	defer s.connecting.Unlock()
	s.firewall.connect(connection)
	s.refresh()
}

// Firewall returns nil when no pfSense is connected.
func (s *Service) Firewall() *Firewall {
	return s.firewall.current()
}

// ConnectSwitch replaces the network switch. Without a connection it disconnects.
func (s *Service) ConnectSwitch(connection *snmp.Connection) {
	s.connecting.Lock()
	defer s.connecting.Unlock()
	s.network.connect(connection)
	s.refresh()
}

// ConnectUPS replaces the UPS that is read from NUT. Without a connection it disconnects.
func (s *Service) ConnectUPS(connection *nut.Connection) {
	s.connecting.Lock()
	defer s.connecting.Unlock()
	s.ups.connect(connection)
	s.refresh()
}

// UPS returns nil when no UPS is read from NUT.
func (s *Service) UPS() *UPS {
	return s.ups.current()
}

// Switch returns nil when no network switch is connected.
func (s *Service) Switch() *Switch {
	return s.network.current()
}

// Connect starts watching a Proxmox server or cluster. It replaces the
// connection with the same ID.
func (s *Service) Connect(server store.ProxmoxServer) error {
	monitor, err := newMonitor(server, s.profiles, s.remember, s.log)
	if err != nil {
		return err
	}
	s.connecting.Lock()
	defer s.connecting.Unlock()
	before := s.replace(server.ID, monitor)
	if before != nil {
		before.close()
	}
	monitor.start()
	s.refresh()
	return nil
}

// Disconnect stops watching a Proxmox server or cluster.
func (s *Service) Disconnect(id int) {
	s.connecting.Lock()
	defer s.connecting.Unlock()
	if before := s.replace(id, nil); before != nil {
		before.close()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.monitors) == 0 {
		// The browsers connect again and start without any history.
		s.history = nil
		s.dropAll()
	}
	s.refresh()
}

// replace returns the monitor that was there before, or nil.
func (s *Service) replace(id int, monitor *Monitor) (before *Monitor) {
	s.mu.Lock()
	defer s.mu.Unlock()
	monitors := []*Monitor{}
	for _, entry := range s.monitors {
		if entry.id == id {
			before = entry
		} else {
			monitors = append(monitors, entry)
		}
	}
	if monitor != nil {
		monitors = append(monitors, monitor)
	}
	slices.SortFunc(monitors, func(a, b *Monitor) int { return a.id - b.id })
	s.monitors = monitors
	return before
}

func (s *Service) watching() []*Monitor {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.monitors
}

// Server returns the monitor of a connection, or nil.
func (s *Service) Server(id int) *Monitor {
	for _, monitor := range s.watching() {
		if monitor.id == id {
			return monitor
		}
	}
	return nil
}

// Host finds a server by its ID, as in "1.pve".
func (s *Service) Host(id string) (*Monitor, string, error) {
	number, node, _ := strings.Cut(id, ".")
	server, err := strconv.Atoi(number)
	if err != nil {
		return nil, "", ErrUnknownServer
	}
	monitor := s.Server(server)
	if monitor == nil {
		return nil, "", ErrUnknownServer
	}
	return monitor, node, monitor.ready(node)
}

// Guest finds the monitor that watches a guest.
func (s *Service) Guest(key store.GuestKey) (*Monitor, error) {
	if monitor := s.Server(key.Server); monitor != nil {
		return monitor, nil
	}
	return nil, ErrUnknownGuest
}

// ParseGuest reads the key of a guest, as in "1.104".
func ParseGuest(text string) (store.GuestKey, error) {
	server, guest, _ := strings.Cut(text, ".")
	var key store.GuestKey
	var first, second error
	key.Server, first = strconv.Atoi(server)
	key.Guest, second = strconv.Atoi(guest)
	if first != nil || second != nil {
		return store.GuestKey{}, ErrUnknownGuest
	}
	return key, nil
}

func (s *Service) SetProfile(key store.GuestKey, profile store.Profile) {
	s.profiles.set(key, profile)
	s.refresh()
}

func (s *Service) SetNASProfile(item store.NASItem, profile store.Profile) {
	s.profiles.setNAS(item, profile)
	s.refresh()
}

// SetControl tells the browsers what the owner allows.
func (s *Service) SetControl(control Control) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.control = control
	s.refresh()
}

// SetRules changes what needs attention.
func (s *Service) SetRules(rules Rules) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rules = rules
	s.refresh()
}

// ChangeSigns saves names for the rack. Servers that are not mentioned keep theirs.
func (s *Service) ChangeSigns(signs store.Signs) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	servers := maps.Clone(s.signs.Servers)
	if servers == nil {
		servers = map[string]string{}
	}
	for id, name := range signs.Servers {
		if name == "" {
			delete(servers, id)
		} else {
			servers[id] = name
		}
	}
	signs.Servers = servers
	dockers := maps.Clone(s.signs.Dockers)
	if dockers == nil {
		dockers = map[int]string{}
	}
	for id, name := range signs.Dockers {
		if name == "" {
			delete(dockers, id)
		} else {
			dockers[id] = name
		}
	}
	signs.Dockers = dockers
	if err := s.memory.SaveSigns(signs); err != nil {
		return err
	}
	s.signs = signs
	s.refresh()
	return nil
}

// remember saves what a server has told about itself.
func (s *Service) remember(id int, identity, local string, members []proxmox.Member) error {
	if err := s.memory.SaveProxmoxMembers(id, identity, members); err != nil {
		return err
	}
	// The name for the rack may be older than the support for clusters.
	number := strconv.Itoa(id)
	s.mu.Lock()
	name, found := s.signs.Servers[number]
	defer s.mu.Unlock()
	if !found || local == "" {
		return nil
	}
	signs := s.signs
	signs.Servers = maps.Clone(signs.Servers)
	delete(signs.Servers, number)
	signs.Servers[hostID(id, local)] = name
	if err := s.memory.SaveSigns(signs); err != nil {
		return err
	}
	s.signs = signs
	return nil
}

// run collects data until the context ends. It works less while nobody watches.
func (s *Service) run(ctx context.Context) {
	for {
		s.collect(ctx)
		interval := idleInterval
		if s.watched() {
			interval = watchedInterval
		}
		select {
		case <-ctx.Done():
			return
		case <-s.wake:
		case <-time.After(interval):
		}
	}
}

func (s *Service) watched() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.subscribers) > 0
}

// Refresh sends a new sample to the browsers as soon as possible.
func (s *Service) Refresh() {
	s.refresh()
}

// refresh asks for a new sample without waiting for the next interval.
func (s *Service) refresh() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// collect asks all servers at once. One that is known to be in trouble does
// not hold up the others, and its answer counts next time.
func (s *Service) collect(ctx context.Context) {
	var waiting []<-chan struct{}
	for _, monitor := range s.watching() {
		if finished := monitor.collect(); !monitor.failing() {
			waiting = append(waiting, finished)
		}
	}
	late := time.After(patience)
	for _, finished := range waiting {
		select {
		case <-finished:
			continue
		case <-ctx.Done():
			return
		case <-late:
		}
		break
	}
	s.report()
}

// report sends the newest state to the browsers.
func (s *Service) report() {
	monitors := s.watching()
	var states []hostState
	problem := &Problem{Title: "No Proxmox server is connected", Since: now(), Setup: true}
	for _, monitor := range monitors {
		states = append(states, monitor.hosts()...)
		problem = monitor.trouble()
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	// Other devices are shown without a server as well, but nothing is before the first server has answered.
	if len(states) == 0 && (len(monitors) > 0 || !s.hasDevices()) {
		if problem != nil && (s.problem == nil || s.problem.Title != problem.Title) {
			s.problem = problem
			s.publish(message{Type: "problem", Problem: problem})
		}
		return
	}
	s.problem = nil
	sample := s.sample(states)
	s.history = slices.DeleteFunc(append(s.history, sample), func(old Sample) bool {
		return sample.Time-old.Time > liveWindow.Seconds()
	})
	s.publish(message{Type: "sample", Samples: []Sample{sample}})
}

// hasDevices tells whether anything other than a Proxmox server is connected.
// It needs the lock to be held.
func (s *Service) hasDevices() bool {
	return s.nas.current() != nil || len(s.dockers) > 0 || s.firewall.current() != nil || s.network.current() != nil || s.ups.current() != nil
}

// sample needs the lock to be held.
func (s *Service) sample(states []hostState) Sample {
	hosts := make([]Host, len(states))
	for index := range states {
		host := &states[index].Host
		host.Sign = s.signs.Servers[host.ID]
		host.Control = s.control.Servers[host.server]
	}
	s.addSensors(states)
	for index, state := range states {
		hosts[index] = state.Host
	}
	sample := Sample{
		Time: now(), Hosts: hosts, NAS: s.nas.current().customize(0, s.profiles), Dockers: s.customizeDockers(), Firewall: s.firewall.reports.complete(s.firewall.current()),
		Signs:   Signs{NAS: s.signs.NAS, Firewall: s.signs.Firewall, Switch: s.signs.Switch, UPS: s.signs.UPS},
		Control: SampleControl{NAS: s.control.NAS},
		Limits:  Limits{Processor: s.rules.Processor},
	}
	if sample.UPS = s.ups.current(); sample.UPS == nil {
		sample.UPS = s.firewall.reports.battery(sample.Firewall)
	}
	sample.Switch = s.network.current().identify(rackDevices(sample), sample.Firewall)
	sample.Answering = answering(sample)
	sample.Attention = attention(sample, states, s.rules, s.raised)
	s.raised = map[string]bool{}
	for _, item := range sample.Attention {
		s.raised[item.ID] = true
	}
	for _, observe := range s.observers {
		observe(&sample)
	}
	return sample
}

type message struct {
	Type    string   `json:"type"`
	Samples []Sample `json:"samples,omitempty"`
	Problem *Problem `json:"problem"`
}

// Subscribe returns the recent history followed by live messages. The channel
// is closed when the service stops or the subscriber is too slow to keep up.
func (s *Service) Subscribe() (messages <-chan []byte, cancel func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	channel := make(chan []byte, subscriberBuffer)
	first, err := json.Marshal(message{Type: "history", Samples: s.history, Problem: s.problem})
	if err == nil {
		channel <- first
	}
	s.subscribers[channel] = struct{}{}
	s.refresh()
	return channel, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.drop(channel)
	}
}

// drop needs the lock to be held.
func (s *Service) drop(channel chan []byte) {
	if _, ok := s.subscribers[channel]; ok {
		delete(s.subscribers, channel)
		close(channel)
	}
}

// dropAll needs the lock to be held.
func (s *Service) dropAll() {
	for channel := range s.subscribers {
		s.drop(channel)
	}
}

// publish needs the lock to be held.
func (s *Service) publish(update message) {
	encoded, err := json.Marshal(update)
	if err != nil {
		s.log.Error("encoding a message", "error", err)
		return
	}
	for channel := range s.subscribers {
		select {
		case channel <- encoded:
		default:
			s.drop(channel)
		}
	}
}

// latest returns the hosts of the newest sample.
func (s *Service) latest() []Host {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.history) == 0 {
		return nil
	}
	return s.history[len(s.history)-1].Hosts
}

func now() float64 {
	return float64(time.Now().UnixMilli()) / 1000
}
