package monitor

import "fmt"

// Rules tell from which value on something needs a look.
type Rules struct {
	// Processor is a temperature in degrees Celsius.
	Processor int `json:"processor"`
	// Storage and GuestDisk are percent of the space.
	Storage   int `json:"storage"`
	GuestDisk int `json:"guestDisk"`
	// StoppedGuests lists guests that start with their server but do not run.
	StoppedGuests bool `json:"stoppedGuests"`
	// MissingBackups lists guests without a backup job.
	MissingBackups bool `json:"missingBackups"`
}

// DefaultRules apply until the owner changes them.
var DefaultRules = Rules{Processor: 85, Storage: 85, GuestDisk: 90, StoppedGuests: true, MissingBackups: true}

const (
	storageFailed   = 0.95
	guestDiskFailed = 0.97
	// A value has to fall this far below its limit before it counts as solved,
	// so one that stays close to the limit does not come and go.
	degreesBelow = 5
	shareBelow   = 0.02
)

// Limits are the rules that the browser shows next to the values.
type Limits struct {
	Processor int `json:"processor"`
}

// Source names a device that findings are about: the ID of a Proxmox server or one of these.
const (
	// SourceNAS is followed by a slash and the number, except for the first one.
	SourceNAS = "nas"
	// SourceDocker is followed by the number of the Docker server.
	SourceDocker   = "docker/"
	SourceFirewall = "firewall"
	// SourceReports is what the program on the firewall sends, which can stop alone.
	SourceReports = "firewall-reports"
	SourceSwitch  = "switch"
	SourceUPS     = "ups"
)

// finder collects what needs a look on one device.
type finder struct {
	rules Rules
	// raised holds the findings of the last sample.
	raised map[string]bool
	// source and host are noted on every finding, and page is put before its page.
	source, host, page string
	items              []Attention
}

// add returns the new finding, which is valid until the next one is added.
func (f *finder) add(id string, level Health, page, format string, values ...any) *Attention {
	f.items = append(f.items, Attention{
		ID: id, Host: f.host, Source: f.source, Level: level, Title: fmt.Sprintf(format, values...), Page: f.page + page,
	})
	return &f.items[len(f.items)-1]
}

// addList mentions the first names and remembers all of them.
func (f *finder) addList(id string, level Health, page, label string, list []string) {
	if len(list) > 0 {
		f.add(id, level, page, "%s: %s", label, names(list)).Subjects = list
	}
}

// fill rates how full something is, from 0 to 1.
func (f *finder) fill(id string, used, capacity, warning, failed float64) (Health, float64) {
	if capacity <= 0 {
		return HealthOK, 0
	}
	if f.raised[id] {
		warning -= shareBelow
	}
	switch full := used / capacity; {
	case full >= max(warning, failed):
		return HealthFailed, full
	case full >= warning:
		return HealthWarning, full
	default:
		return HealthOK, full
	}
}

func share(percent int) float64 {
	return float64(percent) / 100
}
