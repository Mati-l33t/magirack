package monitor

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/Mati-l33t/magirack/internal/pfsense"
	"github.com/Mati-l33t/magirack/internal/snmp"
	"github.com/Mati-l33t/magirack/internal/store"
)

const (
	firewallInterval = 2 * time.Second
	layoutInterval   = time.Minute
	// blockedWindow is long because pfSense only counts anew every few seconds.
	blockedWindow = time.Minute

	pageFirewall = "/firewall"
)

// Firewall is the state of a pfSense firewall.
type Firewall struct {
	Name    string   `json:"name"`
	Version string   `json:"version"`
	Uptime  float64  `json:"uptime"`
	CPU     *float64 `json:"cpu"`
	// Download and Upload are the internet traffic in Mbit/s.
	Download         *float64 `json:"download"`
	Upload           *float64 `json:"upload"`
	BlockedPerMinute *float64 `json:"blockedPerMinute"`
	States           float64  `json:"states"`
	StatesLimit      float64  `json:"statesLimit"`
	// NewPerMinute is the number of new connections.
	NewPerMinute *float64 `json:"newPerMinute"`
	// Memory and disk space are nil when pfSense does not share them.
	MemoryUsed  *float64          `json:"memoryUsed"`
	MemoryTotal *float64          `json:"memoryTotal"`
	DiskUsed    *float64          `json:"diskUsed"`
	DiskTotal   *float64          `json:"diskTotal"`
	Networks    []FirewallNetwork `json:"networks"`
	// Services lists the known ones that are running. With details it has all of them.
	Services []HostService `json:"services"`
	// Details are nil until the owner has installed the program that sends them.
	Details *FirewallDetails `json:"details"`

	// Problem is set while the firewall cannot be reached. The other values are
	// then the last known ones.
	Problem *Problem `json:"problem"`

	address string
	// neighbours are IP addresses by hardware address.
	neighbours map[string]string
	devices    []pfsense.Device
}

type FirewallNetwork struct {
	Name      string   `json:"name"`
	Device    string   `json:"device"`
	Addresses []string `json:"addresses"`
	// Internet is true for the network that leads to the internet.
	Internet bool `json:"internet"`
	Up       bool `json:"up"`
	// Speed is in Mbit/s, or zero.
	Speed float64 `json:"speed"`
	// Devices is the number of devices seen in the network.
	Devices  int      `json:"devices"`
	Received *float64 `json:"received"`
	Sent     *float64 `json:"sent"`
	// BlockedPerMinute counts what was refused when it came in.
	BlockedPerMinute *float64 `json:"blockedPerMinute"`
	// Errors counts damaged packets since pfSense started.
	Errors float64 `json:"errors"`
}

// SeenDevice is a device that the firewall has talked to recently.
type SeenDevice struct {
	Address  string `json:"address"`
	Hardware string `json:"hardware"`
	Network  string `json:"network"`
	// Name is empty for devices that MagiRack does not know.
	Name string `json:"name"`
	// Page is the address of the matching page inside the app, or empty.
	Page string `json:"page"`
	// Note is the description from the DHCP server.
	Note string `json:"note"`
	// Fixed is true when the DHCP server always gives it the same address.
	Fixed bool `json:"fixed"`
}

type firewallWatcher struct {
	follower[Firewall]
	reports reports
}

func newFirewallWatcher(log *slog.Logger) *firewallWatcher {
	return &firewallWatcher{follower: follower[Firewall]{
		name: "pfSense", log: log, describe: describeFirewall,
		problem: func(firewall *Firewall) **Problem { return &firewall.Problem },
	}}
}

// connect replaces the firewall. Without a connection it only disconnects.
func (w *firewallWatcher) connect(connection *snmp.Connection) {
	w.reports.reset(false)
	if connection == nil {
		w.disconnect()
		return
	}
	w.follow(&Firewall{Networks: []FirewallNetwork{}, Services: []HostService{}}, func(ctx context.Context) error { return w.watch(ctx, *connection) })
}

func describeFirewall(err error) string {
	if errors.Is(err, pfsense.ErrModules) {
		return "pfSense no longer shares all values over SNMP"
	}
	return "pfSense does not respond"
}

func (w *firewallWatcher) watch(ctx context.Context, connection snmp.Connection) error {
	session, err := snmp.Open(ctx, connection)
	if err != nil {
		return err
	}
	defer session.Close()
	ticker := time.NewTicker(firewallInterval)
	defer ticker.Stop()

	var layout pfsense.Layout
	var layoutDue time.Time
	var rates firewallRates
	for {
		if time.Now().After(layoutDue) {
			if layout, err = pfsense.ReadLayout(session); err != nil {
				return err
			}
			layoutDue = time.Now().Add(layoutInterval)
		}
		reading, err := pfsense.Read(session, layout)
		if err != nil {
			return err
		}
		state := rates.firewall(time.Now(), layout, reading)
		state.address, state.neighbours, state.devices = connection.Host, layout.Neighbours, layout.Devices
		w.receive(state)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

type firewallMoment struct {
	at      time.Time
	reading pfsense.Reading
}

// firewallRates turns counters into speeds.
type firewallRates struct {
	// moments go back a little further than the window, the newest is last.
	moments []firewallMoment
}

func (r *firewallRates) firewall(at time.Time, layout pfsense.Layout, reading pfsense.Reading) *Firewall {
	firewall := &Firewall{
		Name: layout.Name, Version: layout.Version, Uptime: reading.Uptime, CPU: reading.Processor,
		States: reading.States, StatesLimit: reading.StatesLimit, Networks: []FirewallNetwork{}, Services: []HostService{},
	}
	if reading.Memory != nil {
		firewall.MemoryUsed, firewall.MemoryTotal = &reading.Memory.Used, &reading.Memory.Total
	}
	if layout.Disk != nil {
		firewall.DiskUsed, firewall.DiskTotal = &layout.Disk.Used, &layout.Disk.Total
	}
	for _, name := range layout.Services {
		firewall.Services = append(firewall.Services, HostService{Name: name, State: "running"})
	}
	var before, oldest *firewallMoment
	if len(r.moments) > 0 {
		before, oldest = &r.moments[len(r.moments)-1], &r.moments[0]
		if reading.NewStates != nil && oldest.reading.NewStates != nil {
			firewall.NewPerMinute = perMinute(*oldest.reading.NewStates, *reading.NewStates, at.Sub(oldest.at))
		}
	}
	for _, entry := range layout.Interfaces {
		traffic, state := reading.Traffic[entry.Device], reading.Networks[entry.Device]
		network := FirewallNetwork{
			Name: entry.Name, Device: entry.Device, Addresses: append([]string{}, entry.Addresses...), Internet: entry.Internet,
			Up: state.Up, Speed: state.Speed, Devices: entry.Neighbours, Errors: state.Errors,
		}
		if before != nil {
			if earlier, ok := before.reading.Traffic[entry.Device]; ok {
				network.Received = toMegabits(growth(earlier.Received, traffic.Received, at.Sub(before.at)))
				network.Sent = toMegabits(growth(earlier.Sent, traffic.Sent, at.Sub(before.at)))
			}
		}
		if oldest != nil {
			if blocked, ok := reading.Blocked[entry.Device]; ok {
				if earlier, ok := oldest.reading.Blocked[entry.Device]; ok {
					network.BlockedPerMinute = perMinute(earlier, blocked, at.Sub(oldest.at))
				}
			}
		}
		if entry.Internet {
			firewall.Download, firewall.Upload, firewall.BlockedPerMinute = network.Received, network.Sent, network.BlockedPerMinute
		}
		firewall.Networks = append(firewall.Networks, network)
	}

	r.moments = append(r.moments, firewallMoment{at, reading})
	for len(r.moments) > 2 && at.Sub(r.moments[1].at) >= blockedWindow {
		r.moments = r.moments[1:]
	}
	return firewall
}

func perMinute(before, after float64, elapsed time.Duration) *float64 {
	speed := growth(before, after, elapsed)
	if speed == nil {
		return nil
	}
	return new(*speed * 60)
}

// SeenDevices lists the devices in the networks of the firewall, with the
// names of those that MagiRack knows from elsewhere.
func (s *Service) SeenDevices() []SeenDevice {
	list := []SeenDevice{}
	firewall := s.firewall.current()
	if firewall == nil {
		return list
	}
	known := map[string]SeenDevice{}
	// Without Proxmox there are no hosts, and the list only has fewer names.
	watchers := s.watchingNAS()
	sample := Sample{Hosts: s.latest(), NAS: nasStates(watchers, store.KindNAS), Dockers: nasStates(watchers, store.KindDocker)}
	for _, device := range rackDevices(sample) {
		known[device.address] = SeenDevice{Name: device.name, Page: device.page}
	}
	for _, host := range sample.Hosts {
		for _, guest := range host.Guests {
			if guest.Address != nil {
				known[*guest.Address] = SeenDevice{Name: guest.Name, Page: fmt.Sprintf("%s/%d", host.page(), guest.ID)}
			}
		}
	}
	leases := map[string]pfsense.Lease{}
	s.firewall.reports.mu.Lock()
	for _, lease := range s.firewall.reports.leases {
		leases[lease.Address] = lease
	}
	s.firewall.reports.mu.Unlock()
	for _, device := range firewall.devices {
		entry := known[device.Address]
		entry.Address, entry.Hardware, entry.Network = device.Address, device.Hardware, device.Network
		if lease := leases[device.Address]; strings.EqualFold(lease.Hardware, device.Hardware) {
			entry.Name, entry.Note, entry.Fixed = cmp.Or(entry.Name, lease.Name, lease.Note), lease.Note, lease.Fixed
		}
		list = append(list, entry)
	}
	return list
}

// growth is how much a counter grows per second. It returns nil when the counter started over.
func growth(before, after float64, elapsed time.Duration) *float64 {
	if after < before || elapsed <= 0 {
		return nil
	}
	return new((after - before) / elapsed.Seconds())
}

// firewallAttention lists what the owner should look at on the firewall.
func firewallAttention(firewall *Firewall, f *finder) {
	if firewall == nil {
		return
	}
	if firewall.Problem != nil {
		f.add("firewall", HealthFailed, pageFirewall, "%s", firewall.Problem.Title)
		return
	}
	for _, network := range firewall.Networks {
		if network.Internet && !network.Up {
			f.add("firewall-internet", HealthFailed, pageFirewall, "The internet connection %s is down", network.Name)
		}
	}
	if firewall.DiskUsed != nil {
		if level, full := f.fill("firewall-disk", *firewall.DiskUsed, *firewall.DiskTotal, share(f.rules.Storage), storageFailed); level != HealthOK {
			f.add("firewall-disk", level, pageFirewall, "The disk of pfSense is %.0f%% full", full*100).Value = full
		}
	}
	if level, full := f.fill("firewall-states", firewall.States, firewall.StatesLimit, statesWarning, statesFailed); level != HealthOK {
		f.add("firewall-states", level, pageFirewall, "pfSense uses %.0f%% of its possible connections", full*100).Value = full
	}
}
