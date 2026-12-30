package pbs

import (
	"cmp"
	"context"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Mati-l33t/magirack/internal/nas"
)

// state is what is known about the server. Parts that the server refuses to
// tell stay empty, because the most important ones work with every version.
type state struct {
	node    *node
	version string
	name    string
	network *traffic
	stores  []store
	backups nas.BackupState
	disks   []disk

	services []service
	updates  *int

	storesDue, seldomDue time.Time
}

type node struct {
	CPU       *float64 `json:"cpu"`
	Uptime    float64  `json:"uptime"`
	Processor struct {
		Model   string `json:"model"`
		Threads int    `json:"cpus"`
		Sockets int    `json:"sockets"`
	} `json:"cpuinfo"`
	Kernel struct {
		Release string `json:"release"`
	} `json:"current-kernel"`
	OldKernel string `json:"kversion"`
	Memory    struct {
		Total float64 `json:"total"`
		Used  float64 `json:"used"`
	} `json:"memory"`
	Root struct {
		Total float64 `json:"total"`
		Used  float64 `json:"used"`
	} `json:"root"`
}

type traffic struct {
	In  *float64 `json:"netin"`
	Out *float64 `json:"netout"`
}

type store struct {
	Name    string  `json:"store"`
	Comment string  `json:"comment"`
	Total   float64 `json:"total"`
	Used    float64 `json:"used"`
	Free    float64 `json:"avail"`
	Error   string  `json:"error"`
	// FullAt is missing or in the past while the server cannot tell.
	FullAt  int64 `json:"estimated-full-date"`
	Cleanup struct {
		Indexed float64 `json:"index-data-bytes"`
		Stored  float64 `json:"disk-bytes"`
	} `json:"gc-status"`
}

type disk struct {
	Name   string  `json:"name"`
	Kind   string  `json:"disk-type"`
	Model  string  `json:"model"`
	Serial string  `json:"serial"`
	Size   float64 `json:"size"`
	Status string  `json:"status"`
}

type service struct {
	Name  string `json:"name"`
	State string `json:"state"`
}

// optional forgets that something could not be read, unless nothing can be read any more.
func optional(err error) error {
	if errors.Is(err, nas.ErrReport) {
		return nil
	}
	return err
}

// refresh reads what is due.
func (c *Client) refresh(ctx context.Context, state *state) error {
	now := time.Now()
	if state.node == nil || !now.Before(state.seldomDue) {
		if err := c.readSeldom(ctx, state); err != nil {
			return err
		}
		state.seldomDue = now.Add(seldomInterval)
	}
	if !now.Before(state.storesDue) {
		if err := c.readStores(ctx, state); err != nil {
			return err
		}
		state.storesDue = now.Add(storesInterval)
	}
	var current node
	if err := c.get(ctx, "nodes/localhost/status", nil, &current); err != nil {
		return err
	}
	state.node = &current
	return nil
}

func (c *Client) readSeldom(ctx context.Context, state *state) error {
	var version struct {
		Version string `json:"version"`
		Release string `json:"release"`
	}
	if err := c.get(ctx, "version", nil, &version); err != nil {
		return err
	}
	state.version = strings.Trim(version.Version+"."+version.Release, ".")
	var updates []struct{}
	var disks []disk
	var services []service
	for _, part := range []struct {
		path   string
		result any
		keep   func()
	}{
		{"nodes/localhost/apt/update", &updates, func() { state.updates = new(len(updates)) }},
		{"nodes/localhost/disks/list", &disks, func() { state.disks = disks }},
		{"nodes/localhost/services", &services, func() { state.services = services }},
	} {
		switch err := c.get(ctx, part.path, nil, part.result); {
		case err == nil:
			part.keep()
		case optional(err) != nil:
			return err
		}
	}
	return nil
}

func (c *Client) readStores(ctx context.Context, state *state) error {
	stores, err := c.stores(ctx)
	if err != nil {
		return err
	}
	backups := nas.BackupState{Failed: []string{}, Missing: []string{}}
	machines := map[machine]bool{}
	for _, store := range stores {
		if store.Error != "" {
			backups.Missing = append(backups.Missing, store.Name)
			continue
		}
		groups, err := c.groups(ctx, store.Name)
		if optional(err) != nil {
			return err
		}
		for machine, group := range groups {
			machines[machine] = true
			backups.Count += group.Count
			if group.Newest > 0 && (backups.Newest == nil || group.Newest > *backups.Newest) {
				backups.Newest = &group.Newest
			}
		}
	}
	backups.Machines = len(machines)
	jobs, err := c.jobs(ctx)
	if optional(err) != nil {
		return err
	}
	backups.Failed = failedNow(jobs, time.Now())
	if len(jobs) > 0 {
		state.name = jobs[0].node()
	}

	var history []traffic
	if err := c.get(ctx, "nodes/localhost/rrd", url.Values{"timeframe": {"hour"}, "cf": {"AVERAGE"}}, &history); optional(err) != nil {
		return err
	}
	state.network = nil
	for _, moment := range slices.Backward(history) {
		if moment.In != nil && moment.Out != nil {
			state.network = &moment
			break
		}
	}
	state.stores, state.backups = stores, backups
	return nil
}

func (s *state) report() nas.Report {
	node := s.node
	report := nas.Report{
		System: nas.BackupServer, Name: cmp.Or(s.name, "pbs"), Version: s.version,
		Processor: processor(node.Processor.Sockets, node.Processor.Model), Cores: node.Processor.Threads,
		Kernel: cmp.Or(node.Kernel.Release, node.OldKernel), Uptime: node.Uptime, CPU: node.CPU,
		MemoryUsed: node.Memory.Used, MemoryTotal: node.Memory.Total, Updates: s.updates, Backups: &s.backups,
	}
	if s.network != nil {
		report.Received, report.Sent = s.network.In, s.network.Out
	}
	if node.Root.Total > 0 {
		report.FileSystems = append(report.FileSystems, nas.FileSystem{ID: "/", Name: "System", Used: node.Root.Used, Size: node.Root.Total})
	}
	disks := map[[2]float64]bool{}
	for _, store := range s.stores {
		if store.Total == 0 {
			continue
		}
		kind, disk := nas.TypeStore, [2]float64{store.Total, store.Free}
		if disks[disk] {
			kind = nas.TypeSameDisk
		}
		disks[disk] = true
		report.FileSystems = append(report.FileSystems, nas.FileSystem{ID: "store:" + store.Name, Name: store.Name, Type: kind, Used: store.Used, Size: store.Total})
	}
	for _, disk := range s.disks {
		entry := nas.Disk{Name: disk.Name, Model: disk.Model, Serial: disk.Serial, Size: disk.Size, Kind: disk.Kind}
		if disk.Status == "passed" || disk.Status == "failed" {
			entry.Passed = new(disk.Status == "passed")
		}
		report.Disks = append(report.Disks, entry)
	}
	for _, service := range s.services {
		// A service that is not in use is "dead", for example the one for tapes.
		report.Services = append(report.Services, nas.Service{Name: service.Name, Enabled: service.State != "dead", Running: service.State != "failed"})
	}
	return report
}

func processor(sockets int, model string) string {
	if sockets > 1 {
		return strconv.Itoa(sockets) + " × " + model
	}
	return model
}
