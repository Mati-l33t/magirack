package proxmox

import (
	"bytes"
	"strconv"
	"strings"

	"github.com/Mati-l33t/magirack/internal/bounds"
)

// Number accepts the mix of numbers, numeric strings and placeholders such as
// "N/A" found in API responses. Valid is false when there was no number.
type Number struct {
	Value float64
	Valid bool
}

func (n *Number) UnmarshalJSON(data []byte) error {
	value, err := strconv.ParseFloat(string(bytes.Trim(data, `"`)), 64)
	if err != nil || !bounds.Sane(value) {
		value, err = 0, strconv.ErrSyntax
	}
	*n = Number{Value: value, Valid: err == nil}
	return nil
}

// Pointer returns nil when there is no number.
func (n Number) Pointer() *float64 {
	if !n.Valid {
		return nil
	}
	return &n.Value
}

const (
	KindVM  = "qemu"
	KindLXC = "lxc"
)

// Resource is a guest, storage or node in the cluster overview. Its values
// are collected by Proxmox about every ten seconds.
type Resource struct {
	Type     string `json:"type"`
	Node     string `json:"node"`
	Status   string `json:"status"`
	Name     string `json:"name"`
	VMID     int    `json:"vmid"`
	Template Number `json:"template"`
	Tags     string `json:"tags"`
	Lock     string `json:"lock"`

	CPU        Number `json:"cpu"`
	Cores      Number `json:"maxcpu"`
	Memory     Number `json:"mem"`
	MaxMemory  Number `json:"maxmem"`
	Disk       Number `json:"disk"`
	MaxDisk    Number `json:"maxdisk"`
	NetworkIn  Number `json:"netin"`
	NetworkOut Number `json:"netout"`
	Uptime     Number `json:"uptime"`

	Storage string `json:"storage"`
	Plugin  string `json:"plugintype"`
	Content string `json:"content"`
	Shared  Number `json:"shared"`
}

type NodeStatus struct {
	CPU     Number   `json:"cpu"`
	Uptime  Number   `json:"uptime"`
	Load    []Number `json:"loadavg"`
	Version string   `json:"pveversion"`
	Memory  struct {
		Total Number `json:"total"`
		Used  Number `json:"used"`
	} `json:"memory"`
	Swap struct {
		Total Number `json:"total"`
		Used  Number `json:"used"`
	} `json:"swap"`
	Root struct {
		Total Number `json:"total"`
		Used  Number `json:"used"`
	} `json:"rootfs"`
	Boot struct {
		Mode       string `json:"mode"`
		SecureBoot Number `json:"secureboot"`
	} `json:"boot-info"`
	CPUInfo struct {
		Model   string `json:"model"`
		Sockets Number `json:"sockets"`
		Cores   Number `json:"cores"`
		Threads Number `json:"cpus"`
	} `json:"cpuinfo"`
	Kernel struct {
		Release string `json:"release"`
	} `json:"current-kernel"`
}

type Disk struct {
	Path   string `json:"devpath"`
	Model  string `json:"model"`
	Size   Number `json:"size"`
	Type   string `json:"type"`
	Health string `json:"health"`
	Serial string `json:"serial"`
	// Used names what is on the disk, for example "LVM" or "partitions".
	Used string `json:"used"`
	// LifeLeft is the remaining life of an SSD in percent.
	LifeLeft Number `json:"wearout"`
}

type Update struct {
	Package   string `json:"Package"`
	Title     string `json:"Title"`
	Installed string `json:"OldVersion"`
	Available string `json:"Version"`
}

type Task struct {
	ID   string `json:"upid"`
	Type string `json:"type"`
	// Subject is the ID of a guest, the name of a service or empty.
	Subject   string `json:"id"`
	User      string `json:"user"`
	StartedAt Number `json:"starttime"`
	EndedAt   Number `json:"endtime"`
	Status    string `json:"status"`
}

// Point is one sample of the history kept by Proxmox.
type Point struct {
	Time       Number `json:"time"`
	CPU        Number `json:"cpu"`
	Memory     Number `json:"mem"`
	MemoryUsed Number `json:"memused"`
	NetworkIn  Number `json:"netin"`
	NetworkOut Number `json:"netout"`
}

type GuestConfig struct {
	StartAtBoot Number `json:"onboot"`
	OSType      string `json:"ostype"`
	// Display is the graphics card of a virtual machine, as in
	// "virtio,memory=64" or "serial0".
	Display string `json:"vga"`
}

// HasScreen is false for a virtual machine that shows a serial port instead.
func (c GuestConfig) HasScreen() bool {
	for option := range strings.SplitSeq(c.Display, ",") {
		if strings.HasPrefix(strings.TrimPrefix(option, "type="), "serial") {
			return false
		}
	}
	return true
}

type Snapshot struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	CreatedAt   Number `json:"snaptime"`
}

type BackupJob struct {
	ID       string `json:"id"`
	Enabled  Number `json:"enabled"`
	Schedule string `json:"schedule"`
	Storage  string `json:"storage"`
	NextRun  Number `json:"next-run"`
	Node     string `json:"node"`
	All      Number `json:"all"`
	Guests   string `json:"vmid"`
	Pool     string `json:"pool"`
	Comment  string `json:"comment"`
}
