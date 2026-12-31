package monitor

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Mati-l33t/magirack/internal/certificate"
	"github.com/Mati-l33t/magirack/internal/proxmox"
	"github.com/Mati-l33t/magirack/internal/store"
)

const (
	collectTimeout = 12 * time.Second
	// reachTimeout and nodeTimeout keep one dead server from using up all the time.
	reachTimeout = 4 * time.Second
	nodeTimeout  = 5 * time.Second
	// failuresBeforeProblem keeps a single lost request from raising an alarm.
	failuresBeforeProblem = 2
)

const (
	titleConnecting = "Connecting to Proxmox"
	titleOffline    = "The server is offline"
)

type remember func(id int, identity, local string, members []proxmox.Member) error

// Monitor watches one Proxmox server, or a cluster through one of its servers.
type Monitor struct {
	id       int
	saved    proxmox.Connection
	log      *slog.Logger
	profiles *Profiles
	remember remember
	ctx      context.Context
	cancel   context.CancelFunc
	running  sync.WaitGroup

	mu     sync.Mutex
	client *proxmox.Client
	// path is the connection in use. It leads to another member of the cluster
	// while the usual one does not answer.
	path      proxmox.Connection
	cluster   string
	identity  string
	local     string
	members   []proxmox.Member
	order     []string
	nodes     map[string]*node
	addresses map[int]string
	traffic   trafficMeter
	problem   *Problem
	failures  int
	// round is closed when the current round of requests is over.
	round chan struct{}
}

// node is one server and everything known about it.
type node struct {
	host     Host
	seen     bool
	online   bool
	readAt   time.Time
	problem  *Problem
	failures int
	details  details
	chores   []*chore
}

// hostState is a host together with what is not sent to the browser.
type hostState struct {
	Host
	readAt         time.Time
	backups        *Backups
	failedServices []string
	startsWithHost map[int]bool
}

func newMonitor(server store.ProxmoxServer, profiles *Profiles, remember remember, log *slog.Logger) (*Monitor, error) {
	client, err := proxmox.New(*server.Connection)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	monitor := &Monitor{
		id: server.ID, saved: *server.Connection, profiles: profiles, remember: remember, ctx: ctx, cancel: cancel,
		log:    log.With("server", server.ID),
		client: client, path: *server.Connection, identity: server.Identity, members: server.Members,
		nodes: map[string]*node{}, addresses: map[int]string{}, traffic: trafficMeter{},
	}
	// The servers that were there last time keep their place until they answer.
	for _, member := range server.Members {
		monitor.order = append(monitor.order, member.Name)
		monitor.nodes[member.Name] = monitor.newNode(member.Name)
	}
	return monitor, nil
}

func (m *Monitor) newNode(name string) *node {
	return &node{host: Host{ID: hostID(m.id, name), Name: name, server: m.id}, chores: m.chores()}
}

// hostID names a server in addresses and settings.
func hostID(server int, node string) string {
	return strconv.Itoa(server) + "." + node
}

func (m *Monitor) start() {
	m.running.Go(m.refreshDetails)
}

func (m *Monitor) close() {
	m.cancel()
	m.mu.Lock()
	round := m.round
	m.mu.Unlock()
	if round != nil {
		<-round
	}
	m.running.Wait()
}

// collect starts a round of requests, unless one is still running. The channel
// is closed when the round is over.
func (m *Monitor) collect() <-chan struct{} {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.round != nil {
		return m.round
	}
	round := make(chan struct{})
	m.round = round
	go func() {
		m.read()
		m.mu.Lock()
		defer m.mu.Unlock()
		m.round = nil
		close(round)
	}()
	return round
}

// failing tells whether the connection is known to be in trouble.
func (m *Monitor) failing() bool {
	return m.trouble() != nil
}

// trouble returns the problem of the connection, or nil.
func (m *Monitor) trouble() *Problem {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.problem
}

func (m *Monitor) api() *proxmox.Client {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.client
}

// Path returns the connection that currently works.
func (m *Monitor) Path() proxmox.Connection {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.path
}

// answer is what one server says about itself.
type answer struct {
	status proxmox.NodeStatus
	err    error
}

func (m *Monitor) read() {
	ctx, cancel := context.WithTimeout(m.ctx, collectTimeout)
	defer cancel()
	cluster, err := m.reach(ctx)
	if err != nil {
		m.fail(err)
		return
	}
	client := m.api()
	resources, err := client.Resources(ctx)
	if err != nil {
		m.fail(err)
		return
	}
	answers := make([]answer, len(cluster.Nodes))
	var group sync.WaitGroup
	for index, entry := range cluster.Nodes {
		if entry.Online {
			group.Go(func() {
				ctx, cancel := context.WithTimeout(ctx, nodeTimeout)
				defer cancel()
				status, err := client.NodeStatus(ctx, entry.Name)
				answers[index] = answer{status, err}
			})
		}
	}
	group.Wait()
	if m.ctx.Err() != nil {
		return
	}
	m.receive(cluster, resources, answers)
	m.saveMembers()
}

// reach asks for the servers of the cluster. When nothing answers, the other
// members are asked, because each of them knows the whole cluster.
func (m *Monitor) reach(ctx context.Context) (proxmox.Cluster, error) {
	cluster, err := ask(ctx, m.api())
	if err == nil || !proxmox.Unreachable(err) || ctx.Err() != nil {
		return cluster, err
	}
	type found struct {
		client  *proxmox.Client
		path    proxmox.Connection
		cluster proxmox.Cluster
	}
	paths := m.otherPaths()
	answers := make(chan *found, len(paths))
	for _, path := range paths {
		go func() {
			client, err := proxmox.New(path)
			if err != nil {
				answers <- nil
				return
			}
			cluster, err := ask(ctx, client)
			if err != nil {
				answers <- nil
				return
			}
			answers <- &found{client, path, cluster}
		}()
	}
	for range paths {
		if answer := <-answers; answer != nil {
			m.mu.Lock()
			m.client, m.path = answer.client, answer.path
			m.mu.Unlock()
			m.log.Warn("asking another server of the cluster", "address", answer.path.URL, "error", err)
			return answer.cluster, nil
		}
	}
	return cluster, err
}

func ask(ctx context.Context, client *proxmox.Client) (proxmox.Cluster, error) {
	ctx, cancel := context.WithTimeout(ctx, reachTimeout)
	defer cancel()
	return client.Cluster(ctx)
}

// otherPaths lists every way to the cluster except the one in use. Members
// without a known certificate are left out, so the key never reaches a stranger.
func (m *Monitor) otherPaths() []proxmox.Connection {
	m.mu.Lock()
	defer m.mu.Unlock()
	var paths []proxmox.Connection
	if m.path != m.saved {
		paths = append(paths, m.saved)
	}
	for _, member := range m.members {
		if member.Address == "" || member.Fingerprint == "" || len(m.members) < 2 {
			continue
		}
		if path := m.saved.Through(member); path != m.path {
			paths = append(paths, path)
		}
	}
	return paths
}

func (m *Monitor) fail(err error) {
	if m.ctx.Err() != nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.failures++
	answered := slices.ContainsFunc(m.order, func(name string) bool { return m.nodes[name].seen })
	if m.failures < failuresBeforeProblem && answered {
		return
	}
	if changed := raise(&m.problem, describe(err)); changed {
		m.log.Error("no data from Proxmox", "error", err)
	}
}

// raise keeps the time at which a problem started. It returns false when the
// problem was known before.
func raise(problem **Problem, title string) bool {
	if *problem != nil && (*problem).Title == title {
		return false
	}
	since := now()
	if *problem != nil {
		since = (*problem).Since
	}
	*problem = &Problem{Title: title, Since: since}
	return true
}

func describe(err error) string {
	var network net.Error
	var status proxmox.StatusError
	switch {
	case errors.Is(err, proxmox.ErrUnauthorized):
		return "Proxmox rejects the API token"
	case errors.Is(err, proxmox.ErrForbidden):
		return "The API token lacks permission"
	case errors.Is(err, certificate.ErrChanged):
		return "The certificate of Proxmox has changed"
	case errors.As(err, &network), errors.As(err, &status) && status.Unreachable():
		return "Proxmox does not respond"
	default:
		return "Proxmox gives an unexpected answer"
	}
}

// receive takes over the answers of one round.
func (m *Monitor) receive(cluster proxmox.Cluster, resources []proxmox.Resource, answers []answer) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.problem != nil {
		m.log.Info("Proxmox is reachable again")
	}
	m.failures, m.problem = 0, nil
	m.cluster = cluster.Name

	order := make([]string, len(cluster.Nodes))
	nodes := map[string]*node{}
	names := m.guestNames()
	running := map[int]bool{}
	for index, entry := range cluster.Nodes {
		current := m.nodes[entry.Name]
		if current == nil {
			current = m.newNode(entry.Name)
		}
		order[index], nodes[entry.Name] = entry.Name, current
		if entry.Local {
			m.local = entry.Name
		}
		m.update(current, entry, answers[index])
		current.host.Cluster = cluster.Name
		current.host.addresses = m.addressesOf(entry)
		m.fill(&current.host, resources, names, running)
	}
	m.order, m.nodes = order, nodes
	m.traffic.keep(running)
}

// update notes how a server is doing.
func (m *Monitor) update(current *node, entry proxmox.Node, answer answer) {
	before := current.problem
	current.online = entry.Online
	host := &current.host
	switch {
	case !entry.Online:
		host.CPU, host.MemoryUsed, host.Uptime = 0, 0, 0
		raise(&current.problem, titleOffline)
	case answer.err != nil:
		current.failures++
		if current.failures >= failuresBeforeProblem || !current.seen {
			raise(&current.problem, describe(answer.err))
		}
	default:
		status := answer.status
		current.seen, current.failures, current.problem = true, 0, nil
		current.readAt = time.Now()
		host.Processor = status.CPUInfo.Model
		host.Version = version(status.Version)
		host.Uptime = status.Uptime.Value
		host.CPU = status.CPU.Value
		host.MemoryUsed = status.Memory.Used.Value
		host.MemoryTotal = status.Memory.Total.Value
	}
	switch after := current.problem; {
	case after == nil && before != nil:
		m.log.Info("the server is back", "name", entry.Name)
	case after != nil && (before == nil || before.Title != after.Title):
		m.log.Error("no data from a server", "name", entry.Name, "problem", after.Title, "error", answer.err)
	}
}

// addressesOf lists the addresses at which a server is known in the network.
func (m *Monitor) addressesOf(entry proxmox.Node) []string {
	var addresses []string
	if entry.Address != "" {
		addresses = append(addresses, entry.Address)
	}
	if parsed, err := url.Parse(m.path.URL); err == nil && entry.Local && parsed.Hostname() != entry.Address {
		addresses = append(addresses, parsed.Hostname())
	}
	return addresses
}

// guestNames remembers names, because Proxmox forgets those on a server that
// has been offline for a while.
func (m *Monitor) guestNames() map[int]string {
	names := map[int]string{}
	for _, current := range m.nodes {
		for _, guest := range current.host.Guests {
			names[guest.ID] = guest.ProxmoxName
		}
	}
	return names
}

// fill replaces the guests and storages of a host.
func (m *Monitor) fill(host *Host, resources []proxmox.Resource, names map[int]string, running map[int]bool) {
	guests, storages := []Guest{}, []Storage{}
	for _, resource := range resources {
		if resource.Node != host.Name {
			continue
		}
		switch resource.Type {
		case proxmox.KindVM, proxmox.KindLXC:
			if resource.Template.Value != 1 {
				resource.Name = cmp.Or(resource.Name, names[resource.VMID], fmt.Sprintf("Guest %d", resource.VMID))
				guest := m.guest(resource)
				guests = append(guests, guest)
				running[guest.ID] = guest.Running
			}
		case "storage":
			storages = append(storages, Storage{
				Name:     resource.Storage,
				Type:     resource.Plugin,
				Online:   resource.Status == "available",
				Used:     resource.Disk.Value,
				Capacity: resource.MaxDisk.Value,
				Content:  strings.FieldsFunc(resource.Content, func(r rune) bool { return r == ',' }),
				Shared:   resource.Shared.Value == 1,
			})
		}
	}
	slices.SortFunc(guests, func(a, b Guest) int { return a.ID - b.ID })
	slices.SortFunc(storages, func(a, b Storage) int { return strings.Compare(a.Name, b.Name) })
	host.Guests, host.Storages = guests, storages
}

func (m *Monitor) guest(resource proxmox.Resource) Guest {
	guest := Guest{
		Key:         strconv.Itoa(m.id) + "." + strconv.Itoa(resource.VMID),
		ID:          resource.VMID,
		Name:        resource.Name,
		ProxmoxName: resource.Name,
		Kind:        "lxc",
		Running:     resource.Status == "running",
		Cores:       resource.Cores.Value,
		CPU:         resource.CPU.Value,
		MemoryUsed:  resource.Memory.Value,
		MemoryTotal: resource.MaxMemory.Value,
		DiskTotal:   resource.MaxDisk.Value,
		Uptime:      resource.Uptime.Value,
		Tags:        strings.FieldsFunc(resource.Tags, func(r rune) bool { return strings.ContainsRune(";, ", r) }),
		locked:      resource.Lock != "",
	}
	if resource.Type == proxmox.KindVM {
		// Proxmox reports zero because it cannot look inside a VM disk.
		guest.Kind = "vm"
	} else if guest.Running {
		guest.DiskUsed = resource.Disk.Pointer()
	}
	if address := m.addresses[guest.ID]; address != "" && guest.Running {
		guest.Address = &address
		guest.Self = isOwn(address)
	}
	if guest.Running {
		guest.Received, guest.Sent = m.traffic.measure(resource)
	} else {
		guest.Received, guest.Sent = new(float64), new(float64)
	}
	return guest
}

// hosts returns copies that may be changed.
func (m *Monitor) hosts() []hostState {
	m.mu.Lock()
	defer m.mu.Unlock()
	states := make([]hostState, len(m.order))
	for index, name := range m.order {
		states[index] = m.state(m.nodes[name])
	}
	return states
}

func (m *Monitor) state(current *node) hostState {
	host, known := current.host, current.details
	host.CPUTemperatures, host.FanSpeeds = []float64{}, []float64{}
	host.Guests = append([]Guest{}, host.Guests...)
	for index := range host.Guests {
		guest := &host.Guests[index]
		guest.customize(m.profiles.get(store.GuestKey{Server: m.id, Guest: guest.ID}))
		guest.Backup = m.runningBackup(guest.ID)
	}
	host.Storages = append([]Storage{}, host.Storages...)
	host.Disks = append([]Disk{}, known.disks...)
	host.Pools = append([]Pool{}, known.pools...)
	if known.updates != nil {
		host.Updates = new(len(known.updates))
	}
	host.Problem = cmp.Or(m.problem, current.problem)
	if host.Problem == nil && !current.seen {
		host.Problem = &Problem{Title: titleConnecting, Since: now()}
	}
	return hostState{
		Host: host, readAt: current.readAt, backups: m.backups(host),
		failedServices: known.failedServices, startsWithHost: known.startsWithHost,
	}
}

// ready returns an error unless the server has answered at least once.
func (m *Monitor) ready(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	current := m.nodes[name]
	switch {
	case current == nil && len(m.nodes) > 0:
		return ErrUnknownServer
	case current == nil || !current.seen:
		return ErrNotReady
	default:
		return nil
	}
}

// saveMembers remembers the cluster when something about it has changed.
func (m *Monitor) saveMembers() {
	m.mu.Lock()
	known := map[string]proxmox.Member{}
	for _, member := range m.members {
		known[member.Name] = member
	}
	members := make([]proxmox.Member, len(m.order))
	identity := m.identity
	for index, name := range m.order {
		current := m.nodes[name]
		member := known[name]
		member.Name = name
		if len(current.host.addresses) > 0 {
			member.Address = current.host.addresses[0]
		}
		member.Fingerprint = cmp.Or(current.details.fingerprint, member.Fingerprint)
		members[index] = member
		identity = cmp.Or(current.details.identity, identity)
	}
	if identity == m.identity && slices.Equal(members, m.members) {
		m.mu.Unlock()
		return
	}
	m.members, m.identity = members, identity
	local := m.local
	m.mu.Unlock()
	if err := m.remember(m.id, identity, local, members); err != nil {
		m.log.Error("saving the servers of the cluster", "error", err)
	}
}

// version shortens "pve-manager/9.1.4/4b5d6e7f" to "9.1.4".
func version(text string) string {
	parts := strings.Split(text, "/")
	if len(parts) < 2 {
		return text
	}
	return parts[1]
}

// HostInfo describes a server for the settings page.
type HostInfo struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Version string   `json:"version"`
	Problem *Problem `json:"problem"`
}

// Status describes a connection for the settings page.
type Status struct {
	// Cluster is empty for a server without a cluster.
	Cluster string     `json:"cluster"`
	Hosts   []HostInfo `json:"hosts"`
	Problem *Problem   `json:"problem"`
}

func (m *Monitor) Status() Status {
	status := Status{Hosts: []HostInfo{}, Problem: m.trouble()}
	for _, state := range m.hosts() {
		status.Cluster = state.Cluster
		status.Hosts = append(status.Hosts, HostInfo{state.ID, state.Name, state.Version, state.Problem})
	}
	return status
}
