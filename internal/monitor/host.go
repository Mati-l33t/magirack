package monitor

import (
	"cmp"
	"context"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/Mati-l33t/magirack/internal/proxmox"
)

const (
	hostTasks    = 200
	journalLines = 500
)

// System holds everything about the host that is only read on request. Lists
// that Proxmox refuses to show are empty.
type System struct {
	Kernel  string  `json:"kernel"`
	Boot    string  `json:"boot"`
	Sockets float64 `json:"sockets"`
	Cores   float64 `json:"cores"`
	Threads float64 `json:"threads"`
	// Load is the average number of waiting programs over 1, 5 and 15 minutes.
	Load        []float64 `json:"load"`
	SwapUsed    float64   `json:"swapUsed"`
	SwapTotal   float64   `json:"swapTotal"`
	RootUsed    float64   `json:"rootUsed"`
	RootTotal   float64   `json:"rootTotal"`
	TimeZone    string    `json:"timeZone"`
	NameServers []string  `json:"nameServers"`

	Services     []HostService `json:"services"`
	Interfaces   []Interface   `json:"interfaces"`
	Certificates []Certificate `json:"certificates"`
	Devices      []Device      `json:"devices"`
}

type HostService struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	// State is "running", "failed" or "off".
	State string `json:"state"`
}

type Interface struct {
	Name      string   `json:"name"`
	Type      string   `json:"type"`
	Active    bool     `json:"active"`
	Addresses []string `json:"addresses"`
	Gateway   string   `json:"gateway"`
	// Ports are the members of a bridge or bond.
	Ports   []string `json:"ports"`
	Comment string   `json:"comment"`
}

type Certificate struct {
	File      string   `json:"file"`
	Issuer    string   `json:"issuer"`
	ExpiresAt *float64 `json:"expiresAt"`
}

type Device struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Vendor string `json:"vendor"`
}

// System asks Proxmox for the details of the host.
func (m *Monitor) System(ctx context.Context, node string) (System, error) {
	client := m.api()
	status, err := client.NodeStatus(ctx, node)
	if err != nil {
		return System{}, err
	}
	system := System{
		Kernel:       status.Kernel.Release,
		Boot:         bootMode(status),
		Sockets:      status.CPUInfo.Sockets.Value,
		Cores:        status.CPUInfo.Cores.Value,
		Threads:      status.CPUInfo.Threads.Value,
		Load:         []float64{},
		SwapUsed:     status.Swap.Used.Value,
		SwapTotal:    status.Swap.Total.Value,
		RootUsed:     status.Root.Used.Value,
		RootTotal:    status.Root.Total.Value,
		NameServers:  []string{},
		Services:     []HostService{},
		Interfaces:   []Interface{},
		Certificates: []Certificate{},
		Devices:      []Device{},
	}

	for _, load := range status.Load {
		system.Load = append(system.Load, load.Value)
	}

	var group sync.WaitGroup
	// Every part writes to a field of its own, so they need no lock.
	part := func(name string, load func() error) {
		group.Go(func() {
			if err := load(); err != nil && ctx.Err() == nil {
				m.log.Debug("part of the system page is missing", "part", name, "error", err)
			}
		})
	}
	part("services", func() error {
		found, err := client.Services(ctx, node)
		system.Services = services(found)
		return err
	})
	part("network", func() error {
		found, err := client.Interfaces(ctx, node)
		system.Interfaces = interfaces(found)
		return err
	})
	part("certificates", func() error {
		found, err := client.Certificates(ctx, node)
		for _, entry := range found {
			system.Certificates = append(system.Certificates, Certificate{entry.File, entry.Issuer, entry.ExpiresAt.Pointer()})
		}
		return err
	})
	part("devices", func() error {
		found, err := client.Devices(ctx, node)
		system.Devices = devices(found)
		return err
	})
	part("name servers", func() error {
		found, err := client.NameServers(ctx, node)
		system.NameServers = append(system.NameServers, found...)
		return err
	})
	part("time zone", func() (err error) {
		system.TimeZone, err = client.TimeZone(ctx, node)
		return err
	})
	group.Wait()
	return system, ctx.Err()
}

func bootMode(status proxmox.NodeStatus) string {
	switch {
	case status.Boot.Mode == "efi" && status.Boot.SecureBoot.Value == 1:
		return "UEFI with Secure Boot"
	case status.Boot.Mode == "efi":
		return "UEFI"
	case status.Boot.Mode == "legacy-bios":
		return "BIOS"
	default:
		return ""
	}
}

// services lists failed services first and the ones that are off last.
func services(found []proxmox.Service) []HostService {
	list := []HostService{}
	for _, entry := range found {
		if entry.UnitState == "not-found" {
			continue
		}
		service := HostService{Name: entry.Name, Description: entry.Description, State: "off"}
		switch {
		case entry.State == "failed" || entry.ActiveState == "failed":
			service.State = "failed"
		case entry.State == "running" || entry.ActiveState == "active":
			service.State = "running"
		}
		list = append(list, service)
	}
	sortServices(list)
	return list
}

func sortServices(list []HostService) {
	rank := map[string]int{"failed": 0, "running": 1, "off": 2}
	slices.SortFunc(list, func(a, b HostService) int {
		return cmp.Or(rank[a.State]-rank[b.State], strings.Compare(a.Name, b.Name))
	})
}

func interfaces(found []proxmox.Interface) []Interface {
	list := []Interface{}
	for _, entry := range found {
		addresses := slices.DeleteFunc([]string{entry.IPv4, entry.IPv6}, func(address string) bool { return address == "" })
		list = append(list, Interface{
			Name:      entry.Name,
			Type:      entry.Type,
			Active:    entry.Active.Value == 1,
			Addresses: addresses,
			Gateway:   entry.Gateway,
			Ports:     strings.Fields(entry.Bridged + " " + entry.Bonded),
			Comment:   strings.TrimSpace(entry.Comment),
		})
	}
	// Networks with an address matter most.
	slices.SortFunc(list, func(a, b Interface) int {
		return cmp.Or(
			min(len(b.Addresses), 1)-min(len(a.Addresses), 1),
			strings.Compare(a.Type, b.Type),
			strings.Compare(a.Name, b.Name),
		)
	})
	return list
}

// deviceKinds are the PCI base classes that say something to the owner.
var deviceKinds = map[string]string{
	"01": "Storage",
	"02": "Network",
	"03": "Graphics",
	"04": "Audio and video",
	"0c": "USB and other ports",
	"0d": "Wireless",
	"12": "Accelerator",
}

func devices(found []proxmox.Device) []Device {
	list := []Device{}
	for _, entry := range found {
		class := strings.TrimPrefix(entry.Class, "0x")
		kind := "Other"
		if len(class) >= 2 && deviceKinds[class[:2]] != "" {
			kind = deviceKinds[class[:2]]
		}
		list = append(list, Device{ID: entry.ID, Kind: kind, Name: cmp.Or(entry.Name, "Unknown device"), Vendor: entry.Vendor})
	}
	slices.SortFunc(list, func(a, b Device) int {
		other := func(device Device) int {
			if device.Kind == "Other" {
				return 1
			}
			return 0
		}
		return cmp.Or(other(a)-other(b), strings.Compare(a.Kind, b.Kind), strings.Compare(a.ID, b.ID))
	})
	return list
}

// HostTask is a task together with what it was about.
type HostTask struct {
	Task
	// Subject is the name of a guest, service or storage, or empty.
	Subject string `json:"subject"`
}

// HostTasks lists the tasks of the host and all guests, the newest first.
func (m *Monitor) HostTasks(ctx context.Context, node string, onlyFailed bool) ([]HostTask, error) {
	filter := url.Values{"limit": {strconv.Itoa(hostTasks)}}
	if onlyFailed {
		filter.Set("errors", "1")
	}
	found, err := m.api().Tasks(ctx, node, filter)
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, state := range m.hosts() {
		for _, guest := range state.Guests {
			names[strconv.Itoa(guest.ID)] = guest.Name
		}
	}
	tasks := make([]HostTask, len(found))
	for index, entry := range found {
		tasks[index] = HostTask{Task: task(entry), Subject: cmp.Or(names[entry.Subject], entry.Subject)}
	}
	slices.SortStableFunc(tasks, func(a, b HostTask) int { return cmp.Compare(b.StartedAt, a.StartedAt) })
	return tasks, nil
}

// Journal is the end of the system log.
type Journal struct {
	// Allowed is false when the token may not read the log.
	Allowed bool     `json:"allowed"`
	Lines   []string `json:"lines"`
}

func (m *Monitor) Journal(ctx context.Context, node string) (Journal, error) {
	lines, err := m.api().Journal(ctx, node, journalLines)
	if errors.Is(err, proxmox.ErrForbidden) {
		return Journal{Lines: []string{}}, nil
	}
	return Journal{Allowed: true, Lines: lines}, err
}

func (m *Monitor) refreshPools(ctx context.Context, host Host) error {
	found, err := m.api().Pools(ctx, host.Name)
	if err != nil {
		return err
	}
	pools := make([]Pool, len(found))
	for index, entry := range found {
		health := HealthFailed
		if entry.Health == "ONLINE" {
			health = HealthOK
		}
		pools[index] = Pool{
			Name:     entry.Name,
			Used:     entry.Allocated.Value,
			Capacity: entry.Size.Value,
			State:    strings.ToLower(entry.Health),
			Health:   health,
		}
	}
	m.change(host, func(d *details) { d.pools = pools })
	return nil
}

func (m *Monitor) refreshServices(ctx context.Context, host Host) error {
	found, err := m.api().Services(ctx, host.Name)
	if err != nil {
		return err
	}
	var failed []string
	for _, service := range services(found) {
		if service.State == "failed" {
			failed = append(failed, service.Name)
		}
	}
	m.change(host, func(d *details) { d.failedServices = failed })
	return nil
}
