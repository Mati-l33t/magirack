package monitor

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Mati-l33t/magirack/internal/images"
	"github.com/Mati-l33t/magirack/internal/omv"
	"github.com/Mati-l33t/magirack/internal/registry"
	"github.com/Mati-l33t/magirack/internal/store"
)

const (
	hardDiskHot  = 55
	flashDiskHot = 70
	iconRetry    = 10 * time.Minute
	iconTimeout  = 30 * time.Second
	shortID      = 12
)

// NAS is the state of an OpenMediaVault server.
type NAS struct {
	Name        string   `json:"name"`
	Model       string   `json:"model"`
	Version     string   `json:"version"`
	Processor   string   `json:"processor"`
	Cores       int      `json:"cores"`
	Kernel      string   `json:"kernel"`
	Uptime      float64  `json:"uptime"`
	CPU         *float64 `json:"cpu"`
	Temperature *float64 `json:"temperature"`
	MemoryUsed  float64  `json:"memoryUsed"`
	MemoryTotal float64  `json:"memoryTotal"`
	// Used and Capacity leave out the system disk.
	Used     float64 `json:"used"`
	Capacity float64 `json:"capacity"`
	// Received and Sent are in Mbit/s.
	Received *float64 `json:"received"`
	Sent     *float64 `json:"sent"`
	Updates  *int     `json:"updates"`
	// Restart is true when an update waits for a restart.
	Restart bool `json:"restart"`
	// Logs is false when the script on the server is too old to send its log.
	Logs bool `json:"logs"`
	// Outdated means that the program on the NAS is from before this version of the app.
	Outdated bool `json:"outdated"`
	// Crashed is true on the day after it went down without a shutdown.
	Crashed bool `json:"crashed"`
	// DockerSilent is true when nobody knows what the containers do.
	DockerSilent bool `json:"-"`

	Disks       []NASDisk     `json:"disks"`
	FileSystems []FileSystem  `json:"fileSystems"`
	Arrays      []Array       `json:"arrays"`
	Services    []HostService `json:"services"`
	Containers  []Container   `json:"containers"`
	Machines    []Machine     `json:"machines"`

	// Problem is set while the server cannot be reached. The other values are
	// then the last known ones.
	Problem *Problem `json:"problem"`

	address string
}

type NASDisk struct {
	Disk
	Used     *float64 `json:"used,omitempty"`
	Activity *float64 `json:"activity,omitempty"`
	Hours    *float64 `json:"hours"`
	// Note explains the health in a few words, or is empty.
	Note string `json:"note"`
}

type FileSystem struct {
	Name     string  `json:"name"`
	Type     string  `json:"type"`
	Used     float64 `json:"used"`
	Capacity float64 `json:"capacity"`
}

// Array is a RAID, a ZFS pool or a Btrfs file system on several disks.
type Array struct {
	Name     string  `json:"name"`
	Level    string  `json:"level"`
	Capacity float64 `json:"capacity"`
	// State is one word, for example "rebuilding".
	State  string `json:"state"`
	Health Health `json:"health"`
	// Progress goes from 0 to 1 while the array is being checked or rebuilt.
	Progress *float64 `json:"progress"`
	Disks    []string `json:"disks"`
	Missing  int      `json:"missing"`
}

type Container struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Image   string   `json:"image"`
	Project string   `json:"project"`
	Running bool     `json:"running"`
	Health  Health   `json:"health"`
	Status  string   `json:"status"`
	CPU     *float64 `json:"cpu"`
	Memory  *float64 `json:"memory"`
	// Icon is the ID of an icon, or empty.
	Icon  string `json:"icon"`
	Links []Link `json:"links"`
	// Version is empty when the image does not tell it.
	Version string `json:"version"`
	// Created is when the image was built as a Unix time, or zero.
	Created int64 `json:"created"`
	// Notes is a page with the changes of each version, or empty.
	Notes string `json:"notes"`
	// Update is nil when there is nothing newer.
	Update *images.Update `json:"update"`
	Custom
}

// Custom is what the owner added to a container or machine.
type Custom struct {
	// Title replaces the name on the screen. It is empty when the owner has not chosen one.
	Title string `json:"title"`
	// OwnIcon replaces the icon that was found.
	OwnIcon string      `json:"ownIcon"`
	Apps    []store.App `json:"apps"`
}

func customOf(profile store.Profile) Custom {
	return Custom{Title: profile.Name, OwnIcon: profile.Icon, Apps: append([]store.App{}, profile.Apps...)}
}

// customize returns a copy with the names, icons and links that the owner
// chose, sorted by the names on the screen.
func (n *NAS) customize(profiles *Profiles) *NAS {
	if n == nil {
		return nil
	}
	result := *n
	result.Containers = slices.Clone(n.Containers)
	for index := range result.Containers {
		item := &result.Containers[index]
		item.Custom = customOf(profiles.getNAS(store.NASItem{Kind: omv.KindContainer, Name: item.Name}))
	}
	slices.SortFunc(result.Containers, func(a, b Container) int {
		return cmp.Or(stoppedLast(a.Running, b.Running), compareNames(a.Title, a.Name, b.Title, b.Name))
	})
	result.Machines = slices.Clone(n.Machines)
	for index := range result.Machines {
		item := &result.Machines[index]
		item.Custom = customOf(profiles.getNAS(store.NASItem{Kind: item.Kind, Name: item.Name}))
	}
	slices.SortFunc(result.Machines, func(a, b Machine) int {
		return cmp.Or(stoppedLast(a.Running, b.Running), compareNames(a.Title, a.Name, b.Title, b.Name))
	})
	return &result
}

// compareNames sorts by the name on the screen. The usual name decides between equal ones.
func compareNames(titleA, nameA, titleB, nameB string) int {
	a, b := strings.ToLower(cmp.Or(titleA, nameA)), strings.ToLower(cmp.Or(titleB, nameB))
	return cmp.Or(strings.Compare(a, b), strings.Compare(nameA, nameB))
}

// Has tells whether the container or machine is on the NAS.
func (n *NAS) Has(item store.NASItem) bool {
	if n == nil {
		return false
	}
	if item.Kind == omv.KindContainer {
		return slices.ContainsFunc(n.Containers, func(container Container) bool { return container.Name == item.Name })
	}
	return slices.ContainsFunc(n.Machines, func(machine Machine) bool { return machine.Kind == item.Kind && machine.Name == item.Name })
}

type Link struct {
	Port int    `json:"port"`
	URL  string `json:"url"`
}

type Machine struct {
	Name        string   `json:"name"`
	Kind        string   `json:"kind"`
	Running     bool     `json:"running"`
	State       string   `json:"state"`
	Cores       int      `json:"cores"`
	CPU         *float64 `json:"cpu"`
	MemoryUsed  float64  `json:"memoryUsed"`
	MemoryTotal float64  `json:"memoryTotal"`
	Custom
}

// IconFinder looks up the icon of an app. It returns an empty ID when there is none.
type IconFinder interface {
	Match(ctx context.Context, image, name string) (string, error)
}

// ImageChecker looks for newer versions of images.
type ImageChecker interface {
	// Track takes the images that are in use now.
	Track(list []images.Image)
	// Find returns nil when there is nothing newer.
	Find(image images.Image) *images.Update
	// Version also knows many images that do not tell their version.
	Version(image images.Image) string
}

// NASLog keeps the system log of the NAS.
type NASLog interface {
	// Receive gets every report. It returns true for a day after the NAS went
	// down without a shutdown.
	Receive(report omv.Report) bool
}

// nasWatcher follows one OpenMediaVault server.
type nasWatcher struct {
	follower[NAS]
	icons   IconFinder
	images  ImageChecker
	logbook NASLog

	// found holds the icons by image and name.
	found    map[string]string
	iconsDue time.Time
}

func newNASWatcher(icons IconFinder, log *slog.Logger) *nasWatcher {
	return &nasWatcher{
		follower: follower[NAS]{
			name: "OpenMediaVault", log: log, describe: describeNAS,
			problem: func(nas *NAS) **Problem { return &nas.Problem },
		},
		icons: icons,
		found: map[string]string{},
	}
}

// connect replaces the server. A nil client disconnects.
func (w *nasWatcher) connect(client *omv.Client) {
	if client == nil {
		w.disconnect()
		return
	}
	w.follow(emptyNAS(), func(ctx context.Context) error { return w.watch(ctx, client) })
}

func emptyNAS() *NAS {
	return &NAS{
		Disks: []NASDisk{}, FileSystems: []FileSystem{}, Arrays: []Array{},
		Services: []HostService{}, Containers: []Container{}, Machines: []Machine{},
	}
}

func (w *nasWatcher) watch(ctx context.Context, client *omv.Client) error {
	var background sync.WaitGroup
	defer background.Wait()
	return client.Watch(ctx, func(address string, report omv.Report) {
		nas := convert(address, report, w.knownIcons())
		if w.logbook != nil {
			nas.Crashed = w.logbook.Receive(report)
		}
		w.findUpdates(report, nas)
		w.receive(nas)
		if w.needsIcons(report) {
			background.Go(func() { w.findIcons(ctx, report) })
		}
	})
}

// findUpdates needs the containers in the order of the report.
func (w *nasWatcher) findUpdates(report omv.Report, nas *NAS) {
	if w.images == nil {
		return
	}
	var list []images.Image
	for index, entry := range report.Containers {
		if entry.Build == nil {
			continue
		}
		image := images.Image{
			Name: entry.Image, Digests: entry.Build.Digests, Architecture: entry.Build.Architecture, Version: nas.Containers[index].Version,
		}
		nas.Containers[index].Update, nas.Containers[index].Version = w.images.Find(image), w.images.Version(image)
		list = append(list, image)
	}
	w.images.Track(list)
}

// knownIcons returns a map that is never modified.
func (w *nasWatcher) knownIcons() map[string]string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.found
}

func describeNAS(err error) string {
	switch {
	case errors.Is(err, omv.ErrHostKey):
		return "OpenMediaVault has another SSH key than before"
	case errors.Is(err, omv.ErrUnauthorized):
		return "OpenMediaVault does not accept the key of MagiRack"
	case errors.Is(err, omv.ErrReport):
		return "The report script on OpenMediaVault does not work"
	default:
		return "OpenMediaVault does not respond"
	}
}

func iconKey(container omv.Container) string {
	return container.Image + " " + container.Name
}

func (w *nasWatcher) needsIcons(report omv.Report) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if time.Now().Before(w.iconsDue) {
		return false
	}
	missing := slices.ContainsFunc(report.Containers, func(container omv.Container) bool {
		_, known := w.found[iconKey(container)]
		return !known
	})
	if missing {
		// Also keeps a second search from starting while this one runs.
		w.iconsDue = time.Now().Add(iconRetry)
	}
	return missing
}

func (w *nasWatcher) findIcons(ctx context.Context, report omv.Report) {
	ctx, cancel := context.WithTimeout(ctx, iconTimeout)
	defer cancel()
	found := map[string]string{}
	for _, container := range report.Containers {
		icon, err := w.icons.Match(ctx, container.Image, container.Name)
		if err != nil {
			w.log.Debug("looking up container icons", "error", err)
			return
		}
		found[iconKey(container)] = icon
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.found, w.iconsDue = found, time.Time{}
}

func convert(address string, report omv.Report, icons map[string]string) *NAS {
	nas := emptyNAS()
	nas.address = address
	nas.Name = report.Name
	nas.Model = model(report)
	nas.Version = report.Version
	nas.Processor = strings.Join(strings.Fields(report.Processor), " ")
	nas.Cores = report.Cores
	nas.Kernel = report.Kernel
	nas.Uptime = report.Uptime
	nas.CPU = report.CPU
	nas.Temperature = report.Temperature
	nas.MemoryUsed = report.MemoryUsed
	nas.MemoryTotal = report.MemoryTotal
	nas.Received = toMegabits(report.Received)
	nas.Sent = toMegabits(report.Sent)
	nas.Updates = report.Updates
	nas.Restart = report.Restart
	nas.Logs = report.Log != nil
	nas.Outdated = report.Program < omv.Program
	nas.DockerSilent = report.DockerSilent

	for _, entry := range report.FileSystems {
		nas.FileSystems = append(nas.FileSystems, FileSystem{Name: entry.Name, Type: entry.Type, Used: entry.Used, Capacity: entry.Size})
		// A mergerfs pool only shows files of other file systems again.
		if entry.Name != "System" && entry.Type != "mergerfs" {
			nas.Used += entry.Used
			nas.Capacity += entry.Size
		}
	}
	slices.SortStableFunc(nas.FileSystems, func(a, b FileSystem) int { return cmp.Compare(b.Capacity, a.Capacity) })
	dropped := map[string]string{}
	for _, entry := range report.Arrays {
		nas.Arrays = append(nas.Arrays, array(entry))
		for _, member := range entry.Members {
			if member.Failed {
				dropped[member.Name] = entry.Name
			}
		}
	}
	for _, entry := range report.Disks {
		nas.Disks = append(nas.Disks, nasDisk(entry, report.FileSystems, dropped))
	}
	for _, entry := range report.Services {
		if entry.Enabled {
			state := "running"
			if !entry.Running {
				state = "failed"
			}
			nas.Services = append(nas.Services, HostService{Name: entry.Name, State: state})
		} else {
			nas.Services = append(nas.Services, HostService{Name: entry.Name, State: "off"})
		}
	}
	sortServices(nas.Services)
	for _, entry := range report.Containers {
		nas.Containers = append(nas.Containers, container(address, entry, icons[iconKey(entry)]))
	}
	for _, entry := range report.Machines {
		nas.Machines = append(nas.Machines, Machine{
			Name: entry.Name, Kind: entry.Kind, State: entry.State, Running: entry.State == "running",
			Cores: entry.Cores, CPU: entry.CPU, MemoryUsed: entry.Memory, MemoryTotal: entry.MemoryTotal,
		})
	}
	return nas
}

func stoppedLast(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return -1
	default:
		return 1
	}
}

// model leaves out the texts that some makers forgot to replace.
func model(report omv.Report) string {
	unnamed := func(text string) bool {
		text = strings.ToLower(text)
		return text == "" || strings.Contains(text, "to be filled") || strings.HasPrefix(text, "system ") || text == "default string"
	}
	if !unnamed(report.Product) {
		return report.Product
	}
	if !unnamed(report.Board) {
		return report.Board
	}
	return ""
}

func toMegabits(bytes *float64) *float64 {
	if bytes == nil {
		return nil
	}
	return new(*bytes * 8 / 1e6)
}

func nasDisk(entry omv.Disk, systems []omv.FileSystem, dropped map[string]string) NASDisk {
	disk := NASDisk{
		Disk: Disk{
			ID: entry.Name, Model: entry.Model, Serial: entry.Serial, Kind: entry.Kind, Capacity: entry.Size,
			LifeLeft: entry.LifeLeft, Temperature: entry.Temperature,
		},
		Activity: entry.Activity,
		Hours:    entry.Hours,
	}
	var names []string
	for _, system := range systems {
		if slices.Contains(entry.Holds, system.ID) && system.Size > 0 {
			names = append(names, system.Name)
			// The fullest file system decides how full the disk looks.
			used := min(max(system.Used/system.Size, 0), 1) * entry.Size
			if disk.Used == nil || used > *disk.Used {
				disk.Used = &used
			}
		}
	}
	disk.Use = strings.Join(names, ", ")

	limit := float64(flashDiskHot)
	if entry.Kind == "hdd" {
		limit = hardDiskHot
	}
	array, out := dropped[entry.Name]
	switch {
	case out:
		disk.Health, disk.Note = HealthFailed, "Dropped out of "+array
	case entry.Passed != nil && !*entry.Passed:
		disk.Health, disk.Note = HealthFailed, "SMART test failed"
	case entry.BadSectors > 0:
		disk.Health, disk.Note = HealthWarning, plural(int(entry.BadSectors), "bad sector")
	case entry.Temperature != nil && *entry.Temperature >= limit:
		disk.Health, disk.Note = HealthWarning, "Running hot"
	case entry.Passed != nil:
		disk.Health = HealthOK
	case entry.Asleep:
		disk.Health, disk.Note = HealthUnknown, "Asleep"
	default:
		disk.Health = HealthUnknown
	}
	return disk
}

func plural(count int, name string) string {
	if count == 1 {
		return "1 " + name
	}
	return strconv.Itoa(count) + " " + name + "s"
}

func array(entry omv.Array) Array {
	result := Array{
		Name: entry.Name, Level: levelName(entry.Level), Capacity: entry.Size,
		Progress: entry.Progress, Disks: []string{}, Missing: entry.Missing,
		State: "healthy", Health: HealthOK,
	}
	for _, member := range entry.Members {
		result.Disks = append(result.Disks, member.Name)
	}
	switch {
	case entry.Level == "zfs" && entry.State != "online", entry.State == "inactive":
		result.State, result.Health = entry.State, HealthFailed
	case entry.Missing > 0 && entry.Action == "recover":
		result.State, result.Health = "rebuilding", HealthWarning
	case entry.Missing > 0:
		result.State, result.Health = "degraded", HealthFailed
	case entry.Action == "check", entry.Action == "repair":
		result.State = "checking"
	case entry.Action == "resync", entry.Action == "recover":
		result.State = "syncing"
	case entry.Action == "reshape":
		result.State = "growing"
	}
	return result
}

// levelName turns "raid5" into "RAID 5" and "btrfs raid1" into "Btrfs RAID 1".
func levelName(level string) string {
	words := strings.Fields(level)
	for index, word := range words {
		switch {
		case strings.HasPrefix(word, "raid"):
			words[index] = "RAID " + strings.TrimPrefix(word, "raid")
		case word == "zfs":
			words[index] = "ZFS"
		case word == "btrfs":
			words[index] = "Btrfs"
		}
	}
	return strings.Join(words, " ")
}

// otherPorts belong to services that a browser cannot open.
var otherPorts = []int{21, 22, 25, 53, 111, 139, 445, 465, 587, 853, 993, 1883, 2049, 3306, 5432, 5672, 6379, 6881, 8883, 11211, 27017, 51413}

func container(address string, entry omv.Container, icon string) Container {
	result := Container{
		ID: entry.ID[:min(len(entry.ID), shortID)], Name: entry.Name, Image: entry.Image, Project: entry.Project,
		Running: entry.State == "running", Status: entry.Status, CPU: entry.CPU, Memory: entry.Memory,
		Icon: icon, Links: []Link{}, Health: HealthUnknown,
	}
	if build := entry.Build; build != nil {
		result.Version, result.Created, result.Notes = registry.VersionOf(build.Labels), build.Created, registry.NotesOf(build.Labels)
	}
	switch {
	case entry.State == "restarting", entry.State == "dead":
		result.Health = HealthFailed
	case result.Running && strings.Contains(entry.Status, "unhealthy"):
		result.Health = HealthWarning
	case result.Running:
		result.Health = HealthOK
	}
	for _, port := range entry.Ports {
		if !slices.Contains(otherPorts, port) {
			scheme := "http"
			if port%1000 == 443 {
				scheme = "https"
			}
			result.Links = append(result.Links, Link{port, fmt.Sprintf("%s://%s", scheme, net.JoinHostPort(address, strconv.Itoa(port)))})
		}
	}
	return result
}

const (
	pageNAS        = "/storage"
	pageNASStorage = "/storage/disks"
	pageNASSystem  = "/storage/system"
	pageNASLogs    = "/storage/logs"
)

// nasAttention lists what the owner should look at on the NAS.
func nasAttention(nas *NAS, f *finder) {
	if nas == nil {
		return
	}
	if nas.Problem != nil {
		page := pageNAS
		if nas.Logs {
			page = pageNASLogs
		}
		f.add("nas", HealthFailed, page, "%s", nas.Problem.Title)
		return
	}
	if nas.Crashed {
		f.add("nas-crashed", HealthWarning, pageNASLogs, "OpenMediaVault went down without a shutdown")
	}
	if nas.DockerSilent {
		f.add("nas-docker", HealthFailed, pageNAS, "Docker on the NAS does not answer")
	}
	for _, array := range nas.Arrays {
		if array.Health != HealthOK {
			f.add("nas-array:"+array.Name, array.Health, pageNASStorage, "%s %s is %s", array.Level, array.Name, array.State)
		}
	}
	for _, disk := range nas.Disks {
		switch {
		case disk.Health == HealthFailed, disk.Health == HealthWarning:
			f.add("nas-disk:"+disk.ID, disk.Health, pageNASStorage, "NAS disk %s: %s", disk.ID, strings.ToLower(disk.Note[:1])+disk.Note[1:])
		case disk.LifeLeft != nil && *disk.LifeLeft <= diskLifeLeft:
			f.add("nas-disk:"+disk.ID, HealthWarning, pageNASStorage, "NAS disk %s has %.0f%% of its life left", disk.ID, *disk.LifeLeft*100)
		}
	}
	for _, system := range nas.FileSystems {
		id := "nas-files:" + system.Name
		if level, full := f.fill(id, system.Used, system.Capacity, share(f.rules.Storage), storageFailed); level != HealthOK {
			f.add(id, level, pageNASStorage, "NAS storage %s is %.0f%% full", system.Name, full*100).Value = full
		}
	}
	var failed, broken []string
	for _, service := range nas.Services {
		if service.State == "failed" {
			failed = append(failed, service.Name)
		}
	}
	for _, container := range nas.Containers {
		if container.Health == HealthFailed || container.Health == HealthWarning {
			broken = append(broken, cmp.Or(container.Title, container.Name))
		}
	}
	f.addList("nas-services", HealthFailed, pageNASSystem, "NAS service not running", failed)
	f.addList("nas-containers", HealthWarning, pageNAS, "Container has problems", broken)
}
