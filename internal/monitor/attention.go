package monitor

import (
	"fmt"
	"slices"
	"time"
)

const (
	statesWarning      = 0.8
	statesFailed       = 0.95
	diskLifeLeft       = 0.1
	pageStorage        = "/storage"
	pageBackups        = "/backups"
	pageSystem         = "/system"
	namesInOneSentence = 2
	// startingTime is how long a server may take to start its guests.
	startingTime = 10 * time.Minute
)

// attention lists what the owner should look at, the most serious first.
// Raised holds the IDs of the list before.
func attention(sample Sample, states []hostState, rules Rules, raised map[string]bool) []Attention {
	items := []Attention{}
	look := func(source, host, page string, inspect func(*finder)) {
		found := finder{rules: rules, raised: raised, source: source, host: host, page: page}
		inspect(&found)
		items = append(items, found.items...)
	}
	// A full storage that several servers share is mentioned once.
	shared := map[string]bool{}
	for _, state := range states {
		look(state.ID, state.ID, state.page(), func(f *finder) { hostAttention(state, shared, f) })
	}
	for _, server := range sample.NAS {
		host := ""
		if len(sample.NAS) > 1 {
			host = server.Source()
		}
		look(server.Source(), host, server.page(), func(f *finder) { nasAttention(&server.NAS, nasWords, f) })
	}
	for _, server := range sample.Dockers {
		look(server.Source(), server.Source(), server.page(), func(f *finder) { nasAttention(&server.NAS, dockerWords, f) })
	}
	look(SourceFirewall, "", "", func(f *finder) { firewallAttention(sample.Firewall, f) })
	look(SourceReports, "", "", func(f *finder) { detailsAttention(sample.Firewall, f) })
	look(SourceSwitch, "", "", func(f *finder) { switchAttention(sample.Switch, f) })
	look(SourceUPS, "", pageUPS, func(f *finder) { upsAttention(sample.UPS, sample.Firewall, f) })
	for _, website := range sample.Websites {
		look(website.source(), "", pageWebsites, func(f *finder) { websiteAttention(website, sample.Time, f) })
	}

	slices.SortStableFunc(items, func(a, b Attention) int { return b.Level.severity() - a.Level.severity() })
	return items
}

func hostAttention(host hostState, shared map[string]bool, f *finder) {
	own := func(id string) string { return host.ID + "/" + id }
	if host.Problem != nil {
		// The other values are old, so they say nothing.
		if host.Problem.Title != titleConnecting {
			f.add(own("server"), HealthFailed, "", "%s", host.Problem.Title)
		}
		return
	}

	for _, disk := range host.Disks {
		switch {
		case disk.Health == HealthFailed:
			f.add(own("disk:"+disk.ID), HealthFailed, pageStorage, "Disk %s reports a failure", disk.ID)
		case disk.LifeLeft != nil && *disk.LifeLeft <= diskLifeLeft:
			f.add(own("disk:"+disk.ID), HealthWarning, pageStorage, "Disk %s has %.0f%% of its life left", disk.ID, *disk.LifeLeft*100)
		}
	}
	for _, pool := range host.Pools {
		if pool.Health != HealthOK {
			f.add(own("pool:"+pool.Name), HealthFailed, pageStorage, "ZFS pool %s is %s", pool.Name, pool.State)
		}
	}
	f.addList(own("services"), HealthFailed, pageSystem, "Service failed", host.failedServices)
	for index, temperature := range host.CPUTemperatures {
		id, limit := own(fmt.Sprintf("cpu:%d", index)), f.rules.Processor
		if f.raised[id] {
			limit -= degreesBelow
		}
		if temperature >= float64(limit) {
			f.add(id, HealthWarning, "", "CPU %d is at %.0f °C", index+1, temperature).Value = temperature
		}
	}
	for _, storage := range host.Storages {
		id := own("storage:" + storage.Name)
		if !storage.Online {
			f.add(id, HealthFailed, pageStorage, "Storage %s is offline", storage.Name)
			continue
		}
		if storage.Shared {
			// It stays the same finding when another server tells about it.
			id = fmt.Sprintf("%d/storage:%s", host.server, storage.Name)
		}
		level, full := f.fill(id, storage.Used, storage.Capacity, share(f.rules.Storage), storageFailed)
		if level == HealthOK || shared[id] {
			continue
		}
		shared[id] = storage.Shared
		f.add(id, level, pageStorage, "Storage %s is %.0f%% full", storage.Name, full*100).Value = full
	}
	for _, guest := range host.Guests {
		if guest.DiskUsed == nil {
			continue
		}
		id := own(fmt.Sprintf("guest-disk:%d", guest.ID))
		if level, full := f.fill(id, *guest.DiskUsed, guest.DiskTotal, share(f.rules.GuestDisk), guestDiskFailed); level != HealthOK {
			f.add(id, level, fmt.Sprintf("/%d", guest.ID), "The disk of %s is %.0f%% full", guest.Name, full*100).Value = full
		}
	}
	if f.rules.StoppedGuests && host.Uptime > startingTime.Seconds() {
		var stopped []string
		for _, guest := range host.Guests {
			if !guest.Running && !guest.locked && host.startsWithHost[guest.ID] {
				stopped = append(stopped, guest.Name)
			}
		}
		f.addList(own("guests-stopped"), HealthWarning, "", "Not running", stopped)
	}
	if backups := host.backups; backups != nil {
		var failed, missing []string
		for _, guest := range backups.Guests {
			if guest.Last != nil && !guest.Last.OK {
				failed = append(failed, guest.Name)
			}
			if !guest.Scheduled {
				missing = append(missing, guest.Name)
			}
		}
		f.addList(own("backup-failed"), HealthFailed, pageBackups, "Last backup failed", failed)
		if f.rules.MissingBackups {
			f.addList(own("backup-missing"), HealthWarning, pageBackups, "No backup job", missing)
		}
	}
}

func (h Health) severity() int {
	if h == HealthFailed {
		return 1
	}
	return 0
}

// Worse tells whether a level is more serious than another one, which may be empty.
func (h Health) Worse(than Health) bool {
	return than == "" || h.severity() > than.severity()
}

// names shortens a long list to its first entries and a count.
func names(list []string) string {
	switch {
	case len(list) == 1:
		return list[0]
	case len(list) == namesInOneSentence:
		return list[0] + " and " + list[1]
	default:
		return fmt.Sprintf("%s, %s and %d more", list[0], list[1], len(list)-namesInOneSentence)
	}
}

// answering lists the connected devices, and whether their values are fresh.
func answering(sample Sample) map[string]bool {
	devices := map[string]bool{}
	for _, host := range sample.Hosts {
		devices[host.ID] = host.Problem == nil
	}
	for _, server := range slices.Concat(sample.NAS, sample.Dockers) {
		devices[server.Source()] = server.Problem == nil && server.Uptime > 0
	}
	if firewall := sample.Firewall; firewall != nil {
		devices[SourceFirewall] = firewall.Problem == nil && firewall.Uptime > 0
		if details := firewall.Details; details != nil {
			devices[SourceReports] = devices[SourceFirewall] && !details.Silent && !details.Waiting
			if details.Waiting {
				// The firewall may still tell about a UPS.
				devices[SourceUPS] = false
			}
		}
	}
	if network := sample.Switch; network != nil {
		devices[SourceSwitch] = network.Problem == nil && network.Uptime > 0
	}
	if ups := sample.UPS; ups != nil {
		devices[SourceUPS] = ups.Problem == nil && ups.Status != ""
	}
	for _, website := range sample.Websites {
		devices[website.source()] = website.Problem == nil && website.Delay != nil
	}
	return devices
}
