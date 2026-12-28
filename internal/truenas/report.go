package truenas

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Mati-l33t/magirack/internal/nas"
	"github.com/Mati-l33t/magirack/internal/registry"
)

const mebibyte = 1 << 20

var (
	versionPrefix = regexp.MustCompile(`^TrueNAS-(SCALE-)?`)

	serviceNames = map[string]string{
		"cifs": "SMB", "nfs": "NFS", "ssh": "SSH", "ftp": "FTP", "iscsitarget": "iSCSI", "nvmet": "NVMe-oF", "snmp": "SNMP", "ups": "UPS",
		"webshare": "WebShare",
	}
	// What an alert of TrueNAS means for a disk.
	diskTroubles = map[string]string{
		"SMARTUncorrectedErrors": "Uncorrected errors",
		"SMARTFailedSelfTest":    "Failed a SMART test",
		"DiskTemperatureTooHot":  "Running hot",
	}
	appStates     = map[string]string{"RUNNING": "running", "CRASHED": "dead", "ERROR": "dead"}
	machineStates = map[string]string{"RUNNING": "running", "STOPPED": "stopped", "SUSPENDED": "paused"}
	// Disks that wait in reserve are fine too.
	goodDisks = []string{"ONLINE", "AVAIL", "INUSE"}
)

// report puts everything together. Lines of the log are only in one report. The
// boot ID stays empty, because TrueNAS does not tell a crash from a shutdown.
func (f *facts) report(live live) nas.Report {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.activity.addStart(f.system.Started)
	f.activity.addAlerts(f.alerts)
	processor := live.CPU["cpu"]
	report := nas.Report{
		AppLogs:     true,
		System:      nas.TrueNAS,
		Name:        f.system.Hostname,
		Vendor:      f.system.Manufacturer,
		Product:     f.system.Product,
		Version:     versionPrefix.ReplaceAllString(f.system.Version, ""),
		Processor:   f.system.Processor,
		Cores:       f.system.Cores,
		Uptime:      f.system.Uptime + time.Since(f.asked).Seconds(),
		Temperature: processor.Temperature,
		MemoryTotal: live.Memory.Total,
		// ZFS gives its cache back as soon as somebody else needs the memory.
		MemoryUsed: max(0, live.Memory.Total-live.Memory.Available-live.Memory.Cache),
		Restart:    len(f.reboot.Reasons) > 0,
		Services:   f.reportServices(),
		Log:        f.activity.take(),
		Machines:   f.reportMachines(),
		Containers: f.reportApps(),
	}
	if processor.Usage != nil {
		report.CPU = new(*processor.Usage / 100)
	}
	if f.update.Status != nil {
		report.Updates = new(0)
		if f.update.Status.New != nil {
			report.Updates = new(1)
		}
	}
	report.Received, report.Sent = f.traffic(live)
	f.reportStorage(&report)
	return report
}

// traffic adds up the network cards, without bridges and other virtual ones.
func (f *facts) traffic(live live) (received, sent *float64) {
	if len(live.Cards) == 0 {
		return nil, nil
	}
	received, sent = new(float64), new(float64)
	for name, card := range live.Cards {
		virtual := slices.ContainsFunc(f.cards, func(known networkCard) bool { return known.Name == name && known.Type != "PHYSICAL" })
		if !virtual {
			*received += card.Received
			*sent += card.Sent
		}
	}
	return received, sent
}

func (f *facts) reportServices() []nas.Service {
	var list []nas.Service
	for _, entry := range f.services {
		running := entry.State == "RUNNING"
		// Somebody can also start a service by hand.
		list = append(list, nas.Service{
			Name: cmp.Or(serviceNames[entry.Service], entry.Service), Enabled: entry.Enabled || running, Running: running,
		})
	}
	return list
}

func (f *facts) reportStorage(report *nas.Report) {
	pools := f.pools
	if f.boot != nil {
		pools = append([]pool{*f.boot}, pools...)
		report.FileSystems = append(report.FileSystems, nas.FileSystem{
			ID: f.boot.Name, Name: "System", Type: "zfs", Used: f.boot.Allocated, Size: f.boot.Size,
		})
	}
	for _, entry := range f.datasets {
		report.FileSystems = append(report.FileSystems, nas.FileSystem{
			ID: entry.ID, Name: entry.ID, Type: "zfs", Used: entry.Used.Parsed, Size: entry.Used.Parsed + entry.Available.Parsed,
		})
	}
	members := map[string]vdev{}
	for _, entry := range pools {
		array, disks := describePool(entry)
		report.Arrays = append(report.Arrays, array)
		for _, member := range disks {
			members[member.Disk] = member
		}
	}
	for _, entry := range f.disks {
		disk := nas.Disk{
			Name: entry.Name, Model: entry.Model, Serial: entry.Serial, Size: entry.Size, Kind: strings.ToLower(entry.Type),
			Temperature: f.temperatures[entry.Name], Trouble: f.trouble(entry),
		}
		if strings.HasPrefix(entry.Name, "nvme") {
			disk.Kind = "nvme"
		}
		if entry.Pool != "" {
			disk.Holds = []string{entry.Pool}
		}
		if member, used := members[entry.Name]; used {
			if disk.Trouble == "" && member.Stats.Read+member.Stats.Write+member.Stats.Checksum > 0 {
				disk.Trouble = "ZFS found errors"
			}
			// TrueNAS watches the disks of its pools and has nothing to complain about.
			if disk.Trouble == "" && slices.Contains(goodDisks, member.Status) {
				disk.Passed = new(true)
			}
		}
		report.Disks = append(report.Disks, disk)
	}
}

// trouble finds out whether TrueNAS warns about a disk.
func (f *facts) trouble(disk disk) string {
	for _, alert := range f.alerts {
		if alert.Dismissed || !strings.HasPrefix(alert.Class, "SMART") && !strings.HasPrefix(alert.Class, "DiskTemperature") {
			continue
		}
		for _, key := range []string{"name", "device", "disk"} {
			if name, _ := alert.Args[key].(string); strings.TrimPrefix(name, "/dev/") == disk.Name {
				return cmp.Or(diskTroubles[alert.Class], "TrueNAS warns about it")
			}
		}
	}
	return ""
}

// describePool also returns the disks of the pool.
func describePool(entry pool) (nas.Array, []vdev) {
	array := nas.Array{Name: entry.Name, State: strings.ToLower(entry.Status), Size: entry.Size}
	if array.State == "online" && !entry.Healthy {
		array.State = "unhealthy"
	}
	if entry.Scan != nil && entry.Scan.State == "SCANNING" {
		switch entry.Scan.Function {
		case "RESILVER":
			array.Action = "recover"
		case "SCRUB":
			array.Action = "check"
		}
		if entry.Scan.Percentage != nil && array.Action != "" {
			array.Progress = new(*entry.Scan.Percentage / 100)
		}
	}
	array.Level = strings.TrimSpace("zfs " + level(entry.Topology["data"]))
	var disks []vdev
	for _, part := range []string{"data", "special", "dedup", "log", "cache", "spare"} {
		for _, group := range entry.Topology[part] {
			disks = append(disks, leaves(group)...)
		}
	}
	for _, member := range disks {
		if member.Disk == "" {
			array.Missing++
			continue
		}
		array.Members = append(array.Members, nas.Member{Name: member.Disk, Failed: !slices.Contains(goodDisks, member.Status)})
	}
	return array, disks
}

// level names the kind of the groups in a pool, if all of them are of the same kind. A single disk has none.
func level(groups []vdev) string {
	var kinds []string
	for _, group := range groups {
		kinds = append(kinds, strings.ToLower(group.Type))
	}
	kinds = slices.Compact(kinds)
	switch {
	case len(kinds) != 1, kinds[0] == "disk" && len(groups) == 1:
		return ""
	case kinds[0] == "disk":
		return "stripe"
	default:
		return kinds[0]
	}
}

func leaves(group vdev) []vdev {
	if len(group.Children) == 0 {
		return []vdev{group}
	}
	var list []vdev
	for _, child := range group.Children {
		list = append(list, leaves(child)...)
	}
	return list
}

func (f *facts) reportApps() []nas.Container {
	var list []nas.Container
	for _, entry := range f.apps {
		container := nas.Container{
			ID: cmp.Or(entry.ID, entry.Name), Name: entry.Name, Image: mainImage(entry),
			State: cmp.Or(appStates[entry.State], "exited"), Status: sentence(entry.State),
			Version: cmp.Or(entry.Metadata.AppVersion, entry.Version),
		}
		if entry.Custom {
			// The version of TrueNAS is the word "custom" for all of them.
			container.Version = tagOf(container.Image)
		}
		switch {
		case entry.Upgrade:
			container.Update = cmp.Or(entry.Latest, "version")
		case entry.Images:
			container.Update = "images"
		}
		for _, address := range entry.Portals {
			container.Pages = append(container.Pages, address)
		}
		slices.Sort(container.Pages)
		for _, port := range entry.Workloads.Ports {
			for _, host := range port.Host {
				if port.Protocol == "tcp" && host.Port > 0 {
					container.Ports = append(container.Ports, host.Port)
				}
			}
		}
		slices.Sort(container.Ports)
		container.Ports = slices.Compact(container.Ports)
		if load, known := f.load[entry.Name]; known && container.State == "running" {
			container.CPU, container.Memory = new(load.CPU/100), new(load.Memory)
		}
		list = append(list, container)
	}
	return list
}

// tagOf returns the version in the name of an image. The tag "latest" tells nothing.
func tagOf(image string) string {
	reference, known := registry.Parse(image)
	if !known || reference.Tag == "latest" {
		return ""
	}
	return registry.Clean(reference.Tag)
}

// mainImage picks the image that sounds like the app, and not its database.
func mainImage(entry app) string {
	images := entry.Workloads.Containers
	if len(images) == 0 {
		return entry.Name
	}
	index := slices.IndexFunc(images, func(container workload) bool { return strings.Contains(container.Image, entry.Name) })
	// The checksum after the tag is of no use to anybody.
	name, _, _ := strings.Cut(images[max(index, 0)].Image, "@")
	return name
}

func (f *facts) reportMachines() []nas.Machine {
	var list []nas.Machine
	add := func(kind string, entries []machine) {
		for _, entry := range entries {
			list = append(list, nas.Machine{
				Name: entry.Name, Kind: kind, State: cmp.Or(machineStates[entry.Status.State], strings.ToLower(entry.Status.State)),
				Cores:       max(entry.Sockets, 1) * max(entry.Cores, 1) * max(entry.Threads, 1),
				MemoryTotal: entry.Memory * mebibyte,
			})
		}
	}
	add(nas.KindVM, f.machines)
	add(nas.KindLXC, f.containers)
	for _, entry := range f.instances {
		machine := nas.Machine{
			Name: entry.Name, Kind: nas.KindLXC, State: cmp.Or(machineStates[entry.Status], strings.ToLower(entry.Status)),
			Cores: f.system.Cores, MemoryTotal: f.system.Memory,
		}
		if entry.Type == "VM" {
			machine.Kind = nas.KindVM
		}
		if entry.CPU != nil {
			machine.Cores = cores(*entry.CPU)
		}
		if entry.Memory != nil {
			machine.MemoryTotal = *entry.Memory
		}
		list = append(list, machine)
	}
	return list
}

// cores counts "4" as well as a list of single ones such as "0-2,5".
func cores(text string) int {
	if number, err := strconv.Atoi(text); err == nil {
		return number
	}
	count := 0
	for part := range strings.SplitSeq(text, ",") {
		first, last, isRange := strings.Cut(strings.TrimSpace(part), "-")
		from, err := strconv.Atoi(first)
		if err != nil {
			continue
		}
		to := from
		if isRange {
			if to, err = strconv.Atoi(last); err != nil || to < from {
				continue
			}
		}
		count += to - from + 1
	}
	return count
}

// sentence turns "RUNNING" into "Running".
func sentence(word string) string {
	if word == "" {
		return ""
	}
	return word[:1] + strings.ToLower(word[1:])
}
