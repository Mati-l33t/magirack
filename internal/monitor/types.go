package monitor

import (
	"github.com/Mati-l33t/magirack/internal/store"
)

// Values that a machine does not report are nil and hidden in the browser.

type Sample struct {
	Time float64 `json:"time"`
	// Hosts are the Proxmox servers in the order of the rack.
	Hosts []Host `json:"hosts"`
	// NAS and Dockers are in the order of the rack.
	NAS     []NASServer `json:"nasServers"`
	Dockers []NASServer `json:"dockers"`
	// Firewall is nil when no pfSense is connected.
	Firewall *Firewall `json:"firewall"`
	// Switch is nil when no network switch is connected.
	Switch *Switch `json:"switch"`
	// UPS is nil when the firewall does not know one.
	UPS      *UPS      `json:"ups"`
	Websites []Website `json:"websites"`
	Signs    Signs     `json:"signs"`
	// Racks holds the number of the rack for devices outside of the first one.
	Racks     map[string]int `json:"racks,omitempty"`
	Limits    Limits         `json:"limits"`
	Attention []Attention    `json:"attention"`

	// Answering lists the connected devices by their source, and whether their
	// values are fresh.
	Answering map[string]bool `json:"-"`
}

// Signs are the names that the owner chose for the devices next to the servers.
type Signs struct {
	Firewall string `json:"firewall"`
	Switch   string `json:"switch"`
	UPS      string `json:"ups"`
}

// HostControl tells what the owner allows for the guests of a server.
type HostControl struct {
	// Guests may be started and stopped.
	Guests bool `json:"guests"`
	// Consoles of guests may be opened.
	Consoles bool `json:"consoles"`
	// Backups is the storage for new backups, or empty when nobody may make any.
	Backups string `json:"backups"`
}

type Host struct {
	// ID is made of the number of the connection and the name, as in "1.pve".
	ID   string `json:"id"`
	Name string `json:"name"`
	// Sign is the name that the owner chose, or empty.
	Sign string `json:"sign"`
	// Cluster is empty for a server without a cluster.
	Cluster string      `json:"cluster"`
	Control HostControl `json:"control"`
	// Problem is set while the server cannot be reached. The other values are
	// then the last known ones.
	Problem *Problem `json:"problem"`

	Model           string    `json:"model"`
	Processor       string    `json:"processor"`
	Version         string    `json:"version"`
	Uptime          float64   `json:"uptime"`
	CPU             float64   `json:"cpu"`
	CPUTemperatures []float64 `json:"cpuTemperatures"`
	FanSpeeds       []float64 `json:"fanSpeeds"`
	MemoryUsed      float64   `json:"memoryUsed"`
	MemoryTotal     float64   `json:"memoryTotal"`
	Power           *float64  `json:"power"`
	Updates         *int      `json:"updates"`
	Disks           []Disk    `json:"disks"`
	Pools           []Pool    `json:"pools"`
	Storages        []Storage `json:"storages"`
	Guests          []Guest   `json:"guests"`

	// server is the number of the connection.
	server    int
	addresses []string
}

// page is the address of the server inside the app.
func (h Host) page() string {
	return "/" + h.device()
}

// device names the server among the devices of the rack.
func (h Host) device() string {
	return "server/" + h.ID
}

type Health string

const (
	HealthOK      Health = "ok"
	HealthWarning Health = "warning"
	HealthFailed  Health = "failed"
	HealthUnknown Health = "unknown"
)

type Disk struct {
	ID     string `json:"id"`
	Model  string `json:"model"`
	Serial string `json:"serial"`
	// Kind is "ssd", "hdd", "nvme" or empty.
	Kind string `json:"kind"`
	// Use names what is on the disk, for example "LVM".
	Use      string  `json:"use"`
	Capacity float64 `json:"capacity"`
	// LifeLeft is the remaining life of an SSD from 0 to 1.
	LifeLeft    *float64 `json:"lifeLeft"`
	Temperature *float64 `json:"temperature"`
	Health      Health   `json:"health"`
}

// Pool is a ZFS pool.
type Pool struct {
	Name     string  `json:"name"`
	Used     float64 `json:"used"`
	Capacity float64 `json:"capacity"`
	// State is the word that ZFS uses, for example "degraded".
	State  string `json:"state"`
	Health Health `json:"health"`
}

type Storage struct {
	Name     string  `json:"name"`
	Type     string  `json:"type"`
	Online   bool    `json:"online"`
	Used     float64 `json:"used"`
	Capacity float64 `json:"capacity"`
	// Content lists what may be stored here, for example "backup".
	Content []string `json:"content"`
	// Shared storages are the same on every node.
	Shared bool `json:"shared"`
}

type Guest struct {
	// Key is made of the number of the connection and the ID, as in "1.104".
	Key         string   `json:"key"`
	ID          int      `json:"id"`
	Name        string   `json:"name"`
	ProxmoxName string   `json:"proxmoxName"`
	Kind        string   `json:"kind"`
	Running     bool     `json:"running"`
	Cores       float64  `json:"cores"`
	CPU         float64  `json:"cpu"`
	MemoryUsed  float64  `json:"memoryUsed"`
	MemoryTotal float64  `json:"memoryTotal"`
	DiskUsed    *float64 `json:"diskUsed"`
	DiskTotal   float64  `json:"diskTotal"`
	// Received and Sent are in Mbit/s, and nil until they have been measured.
	Received *float64    `json:"received"`
	Sent     *float64    `json:"sent"`
	Address  *string     `json:"address"`
	Uptime   float64     `json:"uptime"`
	Tags     []string    `json:"tags"`
	Apps     []store.App `json:"apps"`
	// Self is true for the guest in which MagiRack runs.
	Self bool `json:"self"`
	// Saving is true while a backup is made of the guest.
	Saving bool `json:"saving,omitempty"`

	// locked is true while Proxmox works on the guest, for example during a backup.
	locked bool
}

// customize applies the name and links that the owner chose.
func (g *Guest) customize(profile store.Profile) {
	if profile.Name != "" {
		g.Name = profile.Name
	}
	g.Apps = append([]store.App{}, profile.Apps...)
}

// Attention is something the owner should look at.
type Attention struct {
	ID string `json:"id"`
	// Host is the ID of the Proxmox server or the source of another server that it is about. It is
	// empty when there is only one of its kind.
	Host  string `json:"host"`
	Level Health `json:"level"`
	Title string `json:"title"`
	// Page is the address of the matching page inside the app.
	Page string `json:"page"`
	// Since is when it was first noticed.
	Since float64 `json:"since"`
	// Muted is set when the owner does not want to hear about it.
	Muted *Mute `json:"muted"`

	// Source is the device that it is about.
	Source string `json:"-"`
	// Subjects are the names in a list, also those that the title leaves out.
	Subjects []string `json:"-"`
	// Value is what was measured. A higher one is worse.
	Value float64 `json:"-"`
}

// Mute hides something until a moment, or until it is solved when that is zero.
type Mute struct {
	Until float64 `json:"until"`
}

// Problem explains why there is no fresh data.
type Problem struct {
	Title string  `json:"title"`
	Since float64 `json:"since"`
	// Setup is true when a server still has to be connected.
	Setup bool `json:"setup"`
}

type Update struct {
	Package   string `json:"package"`
	Title     string `json:"title"`
	Installed string `json:"installed"`
	Available string `json:"available"`
}

type BackupJob struct {
	ID       string   `json:"id"`
	Comment  string   `json:"comment"`
	Schedule string   `json:"schedule"`
	Storage  string   `json:"storage"`
	Enabled  bool     `json:"enabled"`
	NextRun  *float64 `json:"nextRun"`
}

type GuestBackup struct {
	Key  string `json:"key"`
	ID   int    `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
	// Scheduled tells whether a backup job covers the guest.
	Scheduled bool `json:"scheduled"`
	// Running is true while the guest is saved. Last is still the one before.
	Running     bool          `json:"running"`
	Last        *BackupResult `json:"last"`
	LastSuccess *BackupResult `json:"lastSuccess"`
}

type Backups struct {
	Jobs   []BackupJob   `json:"jobs"`
	Guests []GuestBackup `json:"guests"`
}

type Task struct {
	ID        string   `json:"id"`
	Label     string   `json:"label"`
	StartedAt float64  `json:"startedAt"`
	Duration  *float64 `json:"duration"`
	User      string   `json:"user"`
	Status    string   `json:"status"`
}

type Point struct {
	Time       float64  `json:"time"`
	CPU        *float64 `json:"cpu"`
	MemoryUsed *float64 `json:"memoryUsed"`
	Received   *float64 `json:"received"`
	Sent       *float64 `json:"sent"`
}

type GuestDetails struct {
	StartsWithHost bool       `json:"startsWithHost"`
	Snapshots      []Snapshot `json:"snapshots"`
}

type Snapshot struct {
	Name      string   `json:"name"`
	CreatedAt *float64 `json:"createdAt"`
}
