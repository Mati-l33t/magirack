package pfsense

import (
	"bytes"
	"compress/gzip"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"slices"
	"strings"

	"github.com/Mati-l33t/magirack/internal/bounds"
	"github.com/Mati-l33t/magirack/internal/nut"
)

const (
	// ReportVersion is the version of the program that MagiRack hands out.
	ReportVersion = 3
	// knowsPackages is the first version that finds out whether a package is turned on.
	knowsPackages = 3

	// MostPacked and mostUnpacked limit the size of a report in bytes.
	MostPacked   = 2 << 20
	mostUnpacked = 16 << 20

	reportKeySize = 32
)

var (
	// ErrReport is returned for reports that were not made with the right key.
	ErrReport = errors.New("this is not a report of the connected firewall")
	// ErrReportAddress is returned for an address that pfSense could not use.
	ErrReportAddress = errors.New("enter an address like http://192.168.1.10:8420")

	//go:embed report.php
	reportProgram string
	//go:embed setup.php
	setupCommands string
	// RemoveCommands take the program off the firewall again.
	//go:embed remove.php
	RemoveCommands string
)

// Report is what the program on the firewall sends every few seconds.
type Report struct {
	Version int `json:"version"`
	// Sent is the time of the firewall in milliseconds.
	Sent int64  `json:"sent"`
	Log  []Line `json:"log"`
	// State is nil in most reports, because it takes more work.
	State *State `json:"state"`
}

// Line is one line of the logs.
type Line struct {
	// Time is in microseconds. The logs only know the second, and the rest
	// keeps the lines in their order.
	Time int64
	// Level is the priority of syslog, or nil when the log does not have it.
	Level   *int
	Program string
	Text    string
}

func (l *Line) UnmarshalJSON(data []byte) error {
	fields := []any{&l.Time, &l.Level, &l.Program, &l.Text}
	return json.Unmarshal(data, &fields)
}

// State is what the libraries of pfSense tell. Parts can be missing.
type State struct {
	Interfaces []struct {
		Device string `json:"device"`
		Name   string `json:"name"`
	} `json:"interfaces"`
	Gateways     []Gateway     `json:"gateways"`
	DynamicDNS   []DynamicName `json:"dynamicDNS"`
	Leases       []Lease       `json:"leases"`
	Services     []Service     `json:"services"`
	Tunnels      []Tunnel      `json:"vpn"`
	Temperatures []struct {
		Sensor string  `json:"sensor"`
		Value  float64 `json:"value"`
	} `json:"temperatures"`
	Update struct {
		// Checked is when pfSense last looked for a new version, in seconds.
		Checked int64 `json:"checked"`
		// Version is the new one, or empty.
		Version string `json:"version"`
	} `json:"update"`
	Notices []Notice `json:"notices"`
	Rules   []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"rules"`
	// UPS lists the battery backups. It is nil when their program did not answer.
	UPS   []nut.UPS `json:"ups"`
	Start struct {
		// Unclean is true when the firewall went off without a shutdown.
		Unclean bool `json:"unclean"`
	} `json:"start"`
	// Problems name the parts that could not be read.
	Problems []string `json:"problems"`
}

// everything is what the program calls the state as a whole.
const everything = "state"

// unread names the parts that could not be read. Each problem begins with one.
func (s *State) unread() map[string]bool {
	parts := map[string]bool{}
	for _, problem := range s.Problems {
		part, _, _ := strings.Cut(problem, ":")
		parts[part] = true
	}
	return parts
}

// Readable is false when nothing of the state could be read.
func (s *State) Readable() bool {
	return !s.unread()[everything]
}

// KeepUnread takes the parts that could not be read from the state before, so
// that they do not look empty.
func (s *State) KeepUnread(before *State) {
	if before == nil {
		return
	}
	for part := range s.unread() {
		switch part {
		case "interfaces":
			s.Interfaces = before.Interfaces
		case "gateways":
			s.Gateways = before.Gateways
		case "dynamicDNS":
			s.DynamicDNS = before.DynamicDNS
		case "leases":
			s.Leases = before.Leases
		case "services":
			s.Services = before.Services
		case "vpn":
			s.Tunnels = before.Tunnels
		case "temperatures":
			s.Temperatures = before.Temperatures
		case "update":
			s.Update = before.Update
		case "notices":
			s.Notices = before.Notices
		case "rules":
			s.Rules = before.Rules
		case "start":
			s.Start = before.Start
		}
	}
}

// Gateway is a way to the internet or into a tunnel.
type Gateway struct {
	Name      string `json:"name"`
	Interface string `json:"interface"`
	Address   string `json:"address"`
	Default   bool   `json:"default"`
	// Watched is false when the owner has turned off the monitoring.
	Watched bool `json:"watched"`
	// Down is true when the owner has marked it as down.
	Down bool `json:"down"`
	// Monitor is the address that pfSense pings.
	Monitor string `json:"monitor"`
	// Delay and Deviation are in milliseconds and Loss in percent. They are nil
	// until pfSense has measured them.
	Delay     *float64 `json:"delay"`
	Deviation *float64 `json:"deviation"`
	Loss      *float64 `json:"loss"`
	// The first limit is a warning. From the second one on pfSense counts the gateway as down.
	DelayLimits [2]float64 `json:"delayLimits"`
	LossLimits  [2]float64 `json:"lossLimits"`
}

// DynamicName is a name that pfSense keeps pointed at its own address.
type DynamicName struct {
	Host     string `json:"host"`
	Provider string `json:"provider"`
	Enabled  bool   `json:"enabled"`
	// Address is the one that the provider got at last.
	Address string `json:"address"`
	Updated int64  `json:"updated"`
	// Current is the address of the interface, or empty when it is not a public one.
	Current string `json:"current"`
}

// Lease is an address that the DHCP server gave to a device.
type Lease struct {
	Address  string `json:"address"`
	Hardware string `json:"hardware"`
	Fixed    bool   `json:"fixed"`
	Name     string `json:"name"`
	Note     string `json:"note"`
	Online   bool   `json:"online"`
}

type Service struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Enabled     bool   `json:"enabled"`
	Running     bool   `json:"running"`
}

// Tunnel is a VPN with those who are connected.
type Tunnel struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
	// Serves is true when others connect to it.
	Serves bool   `json:"serves"`
	Peers  []Peer `json:"peers"`
}

type Peer struct {
	Name string `json:"name"`
	// From is the address in the internet, and Address the one in the tunnel.
	From      string `json:"from"`
	Address   string `json:"address"`
	Connected bool   `json:"connected"`
	// Since is when it connected and Seen when it last answered, or zero.
	Since    int64   `json:"since"`
	Seen     int64   `json:"seen"`
	Received float64 `json:"received"`
	Sent     float64 `json:"sent"`
}

// Notice is a message that pfSense shows to its administrator.
type Notice struct {
	Time int64  `json:"time"`
	Text string `json:"text"`
}

// NewReportKey returns a secret for the firewall and MagiRack.
func NewReportKey() string {
	key := make([]byte, reportKeySize)
	rand.Read(key)
	return base64.StdEncoding.EncodeToString(key)
}

// SetupCommands are PHP commands that install the program. Address is where the
// firewall reaches MagiRack.
func SetupCommands(address, key string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(address))
	if err != nil || parsed.Scheme != "http" && parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil ||
		parsed.RawQuery != "" || strings.ContainsAny(parsed.Host+parsed.Path, `'\ `) {
		return "", ErrReportAddress
	}
	address = parsed.Scheme + "://" + parsed.Host + strings.TrimRight(parsed.EscapedPath(), "/")
	program := strings.NewReplacer("{{ADDRESS}}", address, "{{KEY}}", key).Replace(reportProgram)
	return strings.Replace(setupCommands, "{{PROGRAM}}", strings.TrimRight(program, "\n"), 1), nil
}

// OpenReport decrypts and reads a report.
func OpenReport(key string, sealed []byte) (Report, error) {
	var report Report
	secret, err := base64.StdEncoding.DecodeString(key)
	if err != nil || len(secret) != reportKeySize {
		return report, fmt.Errorf("the key for the reports is damaged")
	}
	block, err := aes.NewCipher(secret)
	if err != nil {
		return report, err
	}
	box, err := cipher.NewGCM(block)
	if err != nil {
		return report, err
	}
	if len(sealed) < box.NonceSize() {
		return report, ErrReport
	}
	packed, err := box.Open(nil, sealed[:box.NonceSize()], sealed[box.NonceSize():], nil)
	if err != nil {
		return report, ErrReport
	}
	unpacker, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		return report, err
	}
	plain, err := io.ReadAll(io.LimitReader(unpacker, mostUnpacked))
	if err != nil {
		return report, err
	}
	err = json.Unmarshal(plain, &report)
	bounds.Clamp(&report)
	if report.Version < knowsPackages && report.State != nil {
		report.State.doubtPackages()
	}
	return report, err
}

// ownServices are the ones of pfSense itself. It knows whether they are turned on.
var ownServices = []string{
	"bsnmpd", "captiveportal", "dhcpd", "dhcrelay", "dhcrelay6", "dnsmasq", "dpinger", "igmpproxy", "ipsec", "kea-dhcp4",
	"kea-dhcp6", "miniupnpd", "ntpd", "openvpn", "pcscd", "radvd", "sshd", "syslogd", "unbound",
}

// doubtPackages takes back that the services of packages are enabled. pfSense
// says so about all of them, and older programs passed it on.
func (s *State) doubtPackages() {
	for index := range s.Services {
		service := &s.Services[index]
		service.Enabled = service.Enabled && slices.Contains(ownServices, service.Name)
	}
}
