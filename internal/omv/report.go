package omv

// Program is the version of the program that this app installs on the NAS.
const Program = 4

// Report is one line from the report script. Values that the server does not
// know are nil.
type Report struct {
	Name    string `json:"name"`
	Vendor  string `json:"vendor"`
	Product string `json:"product"`
	Board   string `json:"board"`
	Version string `json:"version"`
	// Program is the version of the program on the NAS. The first ones did not send it.
	Program   int     `json:"program"`
	Processor string  `json:"processor"`
	Cores     int     `json:"cores"`
	Kernel    string  `json:"kernel"`
	Uptime    float64 `json:"uptime"`
	// Boot is another ID after every start of the server.
	Boot        string   `json:"boot"`
	CPU         *float64 `json:"cpu"`
	Temperature *float64 `json:"temperature"`
	MemoryUsed  float64  `json:"memoryUsed"`
	MemoryTotal float64  `json:"memoryTotal"`
	// Received and Sent are in bytes per second.
	Received *float64 `json:"received"`
	Sent     *float64 `json:"sent"`
	Updates  *int     `json:"updates"`
	Restart  bool     `json:"restart"`

	Disks       []Disk       `json:"disks"`
	FileSystems []FileSystem `json:"fileSystems"`
	Arrays      []Array      `json:"arrays"`
	Services    []Service    `json:"services"`
	Containers  []Container  `json:"containers"`
	// DockerSilent is true when Docker should run, but does not answer.
	DockerSilent bool      `json:"dockerSilent"`
	Machines     []Machine `json:"machines"`

	// Log has the new lines of the system log. It is nil when the script on the
	// server is from before there was a log.
	Log []LogLine `json:"log"`
}

// LogLine is one entry of the system log.
type LogLine struct {
	// Time is in microseconds.
	Time int64 `json:"time"`
	// Level is the priority of syslog, from 0 for an emergency to 7 for details.
	Level int `json:"level"`
	// Source is the program that wrote it.
	Source string `json:"source"`
	Text   string `json:"text"`
}

type Disk struct {
	Name   string  `json:"name"`
	Model  string  `json:"model"`
	Serial string  `json:"serial"`
	Size   float64 `json:"size"`
	Kind   string  `json:"kind"`
	// Holds lists the IDs of file systems and arrays on this disk.
	Holds []string `json:"holds"`
	// Activity is the share of time the disk was busy.
	Activity *float64 `json:"activity"`

	// Asleep is true when the disk was in standby at the last check.
	Asleep      bool     `json:"asleep"`
	Passed      *bool    `json:"passed"`
	Temperature *float64 `json:"temperature"`
	BadSectors  float64  `json:"badSectors"`
	Hours       *float64 `json:"hours"`
	LifeLeft    *float64 `json:"lifeLeft"`
}

type FileSystem struct {
	ID   string  `json:"id"`
	Name string  `json:"name"`
	Type string  `json:"type"`
	Used float64 `json:"used"`
	Size float64 `json:"size"`
}

// Array is a software RAID, a ZFS pool or a Btrfs file system on several disks.
type Array struct {
	Name    string  `json:"name"`
	Level   string  `json:"level"`
	State   string  `json:"state"`
	Size    float64 `json:"size"`
	Missing int     `json:"missing"`
	// Action is what the kernel is doing, for example "recover".
	Action   string   `json:"action"`
	Progress *float64 `json:"progress"`
	Members  []Member `json:"members"`
}

type Member struct {
	Name   string `json:"name"`
	Failed bool   `json:"failed"`
}

type Service struct {
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
	Running bool   `json:"running"`
}

// Container is a Docker container.
type Container struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Image string `json:"image"`
	// Project is the name of the Compose project, or empty.
	Project string `json:"project"`
	State   string `json:"state"`
	// Status is a sentence from Docker, for example "Up 3 days (healthy)".
	Status string `json:"status"`
	// Build is nil when Docker tells nothing about the image.
	Build  *Build   `json:"build"`
	Ports  []int    `json:"ports"`
	CPU    *float64 `json:"cpu"`
	Memory *float64 `json:"memory"`
}

// Build tells which version of an image a container runs.
type Build struct {
	Architecture string `json:"architecture"`
	// Digests are those under which the image was downloaded.
	Digests []string `json:"digests"`
	// Created is a Unix time.
	Created int64             `json:"created"`
	Labels  map[string]string `json:"labels"`
}

// Machine is a virtual machine or an LXC container of libvirt.
type Machine struct {
	Name        string   `json:"name"`
	Kind        string   `json:"kind"`
	State       string   `json:"state"`
	Cores       int      `json:"cores"`
	CPU         *float64 `json:"cpu"`
	Memory      float64  `json:"memory"`
	MemoryTotal float64  `json:"memoryTotal"`
}
