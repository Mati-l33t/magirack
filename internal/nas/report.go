package nas

// Report is the state of a NAS at one moment. Values that the server does not
// know are nil.
type Report struct {
	// System is what runs on the NAS, for example "TrueNAS".
	System  string `json:"system"`
	Name    string `json:"name"`
	Vendor  string `json:"vendor"`
	Product string `json:"product"`
	Board   string `json:"board"`
	Version string `json:"version"`
	// Program is the version of the program on the NAS, if there is one. The first ones did not send it.
	Program int `json:"program"`
	// Outdated means that this app has a newer program for the NAS.
	Outdated bool `json:"-"`
	// AppLogs means that the server also sends what its apps write.
	AppLogs   bool    `json:"-"`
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

	// Backups is only there for a server that keeps backups.
	Backups *BackupState `json:"-"`

	// Log has the new lines of the system log. It is nil when the NAS does not
	// share its log.
	Log []LogLine `json:"log"`
}

const (
	// mostOfAKind is more than any server has of one thing.
	mostOfAKind = 1000
	mostLines   = 5000
)

// Limit shortens lists that no real server would send. They would keep the
// browser busy.
func (r *Report) Limit() {
	shorten(&r.Disks, mostOfAKind)
	shorten(&r.FileSystems, mostOfAKind)
	shorten(&r.Arrays, mostOfAKind)
	shorten(&r.Services, mostOfAKind)
	shorten(&r.Containers, mostOfAKind)
	shorten(&r.Machines, mostOfAKind)
	shorten(&r.Log, mostLines)
}

func shorten[T any](list *[]T, most int) {
	*list = (*list)[:min(len(*list), most)]
}

// Levels of log lines, by the numbers of syslog.
const (
	LevelError   = 3
	LevelWarning = 4
	LevelNotice  = 5
	LevelInfo    = 6
)

// LogLine is one entry of the system log or of the log of an app.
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
	// Trouble is what the NAS itself found wrong with the disk, in a few words.
	Trouble string `json:"-"`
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

	// The rest is for a NAS that looks after its apps by itself. Update is another
	// text for each version that waits, and Pages are addresses to open.
	Version string   `json:"-"`
	Update  string   `json:"-"`
	Pages   []string `json:"-"`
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
