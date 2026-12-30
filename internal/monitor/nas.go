package monitor

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Mati-l33t/magirack/internal/images"
	"github.com/Mati-l33t/magirack/internal/nas"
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

// NAS is the state of a server for files.
type NAS struct {
	// System is what runs on it, for example "OpenMediaVault". It is empty until the first report.
	System      string   `json:"system"`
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
	// Used and Capacity leave out the system disk, unless there is nothing else.
	Used     float64 `json:"used"`
	Capacity float64 `json:"capacity"`
	// Received and Sent are in Mbit/s.
	Received *float64 `json:"received"`
	Sent     *float64 `json:"sent"`
	Updates  *int     `json:"updates"`
	// Restart is true when an update waits for a restart.
	Restart bool `json:"restart"`
	// Logs is false when the NAS does not share its log.
	Logs bool `json:"logs"`
	// AppLogs tells whether AppLog works.
	AppLogs bool `json:"appLogs"`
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
	// Backups is only there for a server that keeps backups.
	Backups *nas.BackupState `json:"backups,omitempty"`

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
func (n *NAS) customize(server int, profiles *Profiles) *NAS {
	if n == nil {
		return nil
	}
	result := *n
	result.Containers = slices.Clone(n.Containers)
	for index := range result.Containers {
		item := &result.Containers[index]
		item.Custom = customOf(profiles.getNAS(store.NASItem{Server: server, Kind: nas.KindContainer, Name: item.Name}))
	}
	slices.SortFunc(result.Containers, func(a, b Container) int {
		return cmp.Or(stoppedLast(a.Running, b.Running), compareNames(a.Title, a.Name, b.Title, b.Name))
	})
	result.Machines = slices.Clone(n.Machines)
	for index := range result.Machines {
		item := &result.Machines[index]
		item.Custom = customOf(profiles.getNAS(store.NASItem{Server: server, Kind: item.Kind, Name: item.Name}))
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

func (n *NAS) has(item store.NASItem) bool {
	if n == nil {
		return false
	}
	if item.Kind == nas.KindContainer {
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
	// Track takes the images that are in use on a server now.
	Track(server string, list []images.Image)
	// Find returns nil when there is nothing newer.
	Find(image images.Image) *images.Update
	// Version also knows many images that do not tell their version.
	Version(image images.Image) string
}

// NASLog keeps the system logs of the NAS.
type NASLog interface {
	// Receive gets every report of a NAS by its number. It returns true for a day
	// after the NAS went down without a shutdown.
	Receive(server int, report nas.Report) bool
}

// nasWatcher follows a NAS or a Docker server until it is closed.
type nasWatcher struct {
	follower[NAS]
	device NASDevice
	icons  IconFinder
	// images and logbook can be nil.
	images  ImageChecker
	logbook NASLog

	// found holds the icons by image and name.
	found    map[string]string
	iconsDue time.Time
}

var (
	// ErrNoAppLogs is for a NAS that keeps the logs of its apps to itself.
	ErrNoAppLogs = errors.New("this NAS does not share the logs of its apps")
	// ErrNoBackups is for a NAS that is not there for backups.
	ErrNoBackups = errors.New("this server does not keep backups")
)

func newNASWatcher(device NASDevice, icons IconFinder, images ImageChecker, log *slog.Logger) *nasWatcher {
	name := device.name()
	return &nasWatcher{
		follower: follower[NAS]{
			name: "the " + name, log: log.With("device", device.source()), describe: func(err error) string { return describeNAS(name, err) },
			problem: func(nas *NAS) **Problem { return &nas.Problem },
		},
		device: device,
		icons:  icons,
		images: images,
		found:  map[string]string{},
	}
}

func (w *nasWatcher) start() {
	empty := emptyNAS()
	empty.System = w.device.Client.System()
	w.follow(empty, w.watch)
}

func (w *nasWatcher) close() {
	w.disconnect()
	if w.images != nil {
		w.images.Track(w.device.source(), nil)
	}
}

// appLog asks the server what an app wrote lately.
func (w *nasWatcher) appLog(ctx context.Context, name string) ([]nas.LogLine, error) {
	client, able := w.device.Client.(nas.AppLogs)
	if !able {
		return nil, ErrNoAppLogs
	}
	return client.AppLog(ctx, name)
}

// backups asks the server for a list of everything on it.
func (w *nasWatcher) backups(ctx context.Context) (nas.BackupList, error) {
	client, able := w.device.Client.(nas.Backups)
	if !able {
		return nas.BackupList{}, ErrNoBackups
	}
	return client.Backups(ctx)
}

func emptyNAS() *NAS {
	return &NAS{
		Disks: []NASDisk{}, FileSystems: []FileSystem{}, Arrays: []Array{},
		Services: []HostService{}, Containers: []Container{}, Machines: []Machine{},
	}
}

func (w *nasWatcher) watch(ctx context.Context) error {
	var background sync.WaitGroup
	defer background.Wait()
	return w.device.Client.Watch(ctx, func(address string, report nas.Report) {
		report.Limit()
		nas := convert(address, report, w.knownIcons())
		if w.logbook != nil {
			nas.Crashed = w.logbook.Receive(w.device.ID, report)
		}
		w.findUpdates(report, nas)
		w.receive(nas)
		if w.needsIcons(report) {
			background.Go(func() { w.findIcons(ctx, report) })
		}
	})
}

// findUpdates needs the containers in the order of the report.
func (w *nasWatcher) findUpdates(report nas.Report, nas *NAS) {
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
	w.images.Track(w.device.source(), list)
}

// knownIcons returns a map that is never modified.
func (w *nasWatcher) knownIcons() map[string]string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.found
}

func describeNAS(name string, err error) string {
	switch {
	case errors.Is(err, nas.ErrIdentity):
		return "The " + name + " has another key or certificate than before"
	case errors.Is(err, nas.ErrUnauthorized):
		return "The " + name + " does not accept the key of MagiRack"
	case errors.Is(err, nas.ErrReport):
		return "The " + name + " does not report its state"
	default:
		return "The " + name + " does not respond"
	}
}

func iconKey(container nas.Container) string {
	return container.Image + " " + container.Name
}

func (w *nasWatcher) needsIcons(report nas.Report) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if time.Now().Before(w.iconsDue) {
		return false
	}
	missing := slices.ContainsFunc(report.Containers, func(container nas.Container) bool {
		_, known := w.found[iconKey(container)]
		return !known
	})
	if missing {
		// Also keeps a second search from starting while this one runs.
		w.iconsDue = time.Now().Add(iconRetry)
	}
	return missing
}

func (w *nasWatcher) findIcons(ctx context.Context, report nas.Report) {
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

func convert(address string, report nas.Report, icons map[string]string) *NAS {
	nas := emptyNAS()
	nas.address = address
	nas.System = report.System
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
	nas.Outdated, nas.AppLogs = report.Outdated, report.AppLogs
	nas.DockerSilent = report.DockerSilent
	nas.Backups = report.Backups

	for _, entry := range report.FileSystems {
		nas.FileSystems = append(nas.FileSystems, FileSystem{Name: entry.Name, Type: entry.Type, Used: entry.Used, Capacity: entry.Size})
		// These only show the space of other file systems again.
		again := entry.Type == "mergerfs" || entry.Type == typeSameDisk
		if entry.Name != "System" && !again {
			nas.Used += entry.Used
			nas.Capacity += entry.Size
		}
	}
	if nas.Capacity == 0 {
		// Everything is on the system disk.
		for _, system := range nas.FileSystems {
			nas.Used += system.Used
			nas.Capacity += system.Capacity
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
func model(report nas.Report) string {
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

func nasDisk(entry nas.Disk, systems []nas.FileSystem, dropped map[string]string) NASDisk {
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
	case entry.Trouble != "":
		disk.Health, disk.Note = HealthWarning, entry.Trouble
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

func array(entry nas.Array) Array {
	result := Array{
		Name: entry.Name, Level: levelName(entry.Level), Capacity: entry.Size,
		Progress: entry.Progress, Disks: []string{}, Missing: entry.Missing,
		State: "healthy", Health: HealthOK,
	}
	for _, member := range entry.Members {
		result.Disks = append(result.Disks, member.Name)
	}
	switch {
	case entry.State == "degraded" && entry.Action == "recover":
		result.State, result.Health = "rebuilding", HealthWarning
	case strings.HasPrefix(entry.Level, "zfs") && entry.State != "online", entry.State == "inactive":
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

// appWord is what the system calls the things it runs in Docker.
func (n *NAS) appWord() string {
	if n.System == nas.TrueNAS {
		return "App"
	}
	return "Container"
}

// levelName turns "raid5" into "RAID 5", "btrfs raid1" into "Btrfs RAID 1" and "zfs raidz2" into "ZFS RAID-Z2".
func levelName(level string) string {
	words := strings.Fields(level)
	for index, word := range words {
		switch {
		case strings.HasPrefix(word, "raidz"):
			words[index] = "RAID-Z" + strings.TrimPrefix(word, "raidz")
		case word == "draid":
			words[index] = "dRAID"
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

func container(address string, entry nas.Container, icon string) Container {
	result := Container{
		ID: entry.ID[:min(len(entry.ID), shortID)], Name: entry.Name, Image: entry.Image, Project: entry.Project,
		Running: entry.State == "running", Status: entry.Status, CPU: entry.CPU, Memory: entry.Memory,
		Icon: icon, Links: []Link{}, Health: HealthUnknown,
	}
	if build := entry.Build; build != nil {
		result.Version, result.Created, result.Notes = registry.VersionOf(build.Labels), build.Created, registry.NotesOf(build.Labels)
	}
	if entry.Version != "" {
		result.Version = entry.Version
	}
	if entry.Update != "" {
		result.Update = &images.Update{ID: entry.Update}
	}
	switch {
	case entry.State == "restarting", entry.State == "dead":
		result.Health = HealthFailed
	case result.Running && strings.Contains(entry.Status, "unhealthy"):
		result.Health = HealthWarning
	case result.Running:
		result.Health = HealthOK
	}
	for _, page := range entry.Pages {
		if link, ok := pageLink(address, page); ok {
			result.Links = append(result.Links, link)
		}
	}
	if len(result.Links) > 0 {
		return result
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

// pageLink completes the address of a page that a NAS knows for an app. It often
// has no real server name, because the app listens on all addresses.
func pageLink(address, page string) (Link, bool) {
	target, err := url.Parse(page)
	if err != nil || target.Scheme != "http" && target.Scheme != "https" {
		return Link{}, false
	}
	port, err := strconv.Atoi(cmp.Or(target.Port(), map[string]string{"http": "80", "https": "443"}[target.Scheme]))
	if err != nil {
		return Link{}, false
	}
	host := target.Hostname()
	if known, err := netip.ParseAddr(host); host == "" || err == nil && known.IsUnspecified() {
		target.Host = net.JoinHostPort(address, strconv.Itoa(port))
	}
	return Link{port, target.String()}, true
}

const (
	pageNAS        = "/storage"
	pageNASStorage = "/disks"
	pageNASSystem  = "/system"
	pageNASLogs    = "/logs"
	// typeSameDisk is for a store for backups that shares its disk with another one.
	typeSameDisk = nas.TypeSameDisk
)

// words name the parts of a server. Findings about a Docker server come with its name.
type words struct {
	docker, disk, storage, service string
}

var (
	nasWords    = words{"Docker on the NAS", "NAS disk", "NAS storage", "NAS service"}
	dockerWords = words{"Docker", "Disk", "Storage", "Service"}
)

// nasAttention lists what the owner should look at on a NAS or a Docker server.
func nasAttention(nas *NAS, words words, f *finder) {
	if nas == nil {
		return
	}
	if nas.Problem != nil {
		page := ""
		if nas.Logs {
			page = pageNASLogs
		}
		f.add(f.source, HealthFailed, page, "%s", nas.Problem.Title)
		return
	}
	own := func(id string) string { return f.source + "-" + id }
	if nas.Crashed {
		f.add(own("crashed"), HealthWarning, pageNASLogs, "The NAS went down without a shutdown")
	}
	if nas.DockerSilent {
		f.add(own("docker"), HealthFailed, "", "%s does not answer", words.docker)
	}
	for _, array := range nas.Arrays {
		if array.Health != HealthOK {
			f.add(own("array:"+array.Name), array.Health, pageNASStorage, "%s %s is %s", array.Level, array.Name, array.State)
		}
	}
	for _, disk := range nas.Disks {
		switch {
		case disk.Health == HealthFailed, disk.Health == HealthWarning:
			f.add(own("disk:"+disk.ID), disk.Health, pageNASStorage, "%s %s: %s", words.disk, disk.ID, strings.ToLower(disk.Note[:1])+disk.Note[1:])
		case disk.LifeLeft != nil && *disk.LifeLeft <= diskLifeLeft:
			f.add(own("disk:"+disk.ID), HealthWarning, pageNASStorage, "%s %s has %.0f%% of its life left", words.disk, disk.ID, *disk.LifeLeft*100)
		}
	}
	for _, system := range nas.FileSystems {
		id := own("files:" + system.Name)
		if level, full := f.fill(id, system.Used, system.Capacity, share(f.rules.Storage), storageFailed); level != HealthOK {
			f.add(id, level, pageNASStorage, "%s %s is %.0f%% full", words.storage, system.Name, full*100).Value = full
		}
	}
	if nas.Backups != nil {
		f.addList(own("stores"), HealthFailed, pageBackups, "Backup store not available", nas.Backups.Missing)
		f.addList(own("backup-jobs"), HealthFailed, pageBackups, "Failed on the backup server", nas.Backups.Failed)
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
	f.addList(own("services"), HealthFailed, pageNASSystem, words.service+" not running", failed)
	f.addList(own("containers"), HealthWarning, "", nas.appWord()+" has problems", broken)
}
