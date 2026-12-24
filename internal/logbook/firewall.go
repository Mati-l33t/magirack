package logbook

import (
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Mati-l33t/magirack/internal/pfsense"
	"github.com/Mati-l33t/magirack/internal/store"
)

const (
	keepPackets  = 7 * 24 * time.Hour
	mostPackets  = 200_000
	keepFirewall = 14 * 24 * time.Hour
	mostFirewall = 60_000

	// Equal packets within this time become one entry.
	together = time.Minute
	// ahead is how far the times in the log may be ahead of the clock of the firewall.
	ahead = time.Hour

	mostCounted = 8
)

// Topics of the logs, as the browser names them.
const (
	topicInternet = "internet"
	topicDevices  = "devices"
	topicVPN      = "vpn"
	topicAccess   = "access"
	topicPower    = "power"
	topicSystem   = "system"
)

// Priorities of syslog.
const (
	levelError   = 3
	levelWarning = 4
	levelNotice  = 5
	levelInfo    = 6
)

var programTopics = map[string]string{
	"dpinger": topicInternet, "ppp": topicInternet, "dhclient": topicInternet, "dhcp6c": topicInternet, "rc.gateway_alarm": topicInternet,
	"unbound": topicInternet, "filterdns": topicInternet,
	"dhcpd": topicDevices, "dhcpleases": topicDevices, "kea-dhcp4": topicDevices, "kea-dhcp6": topicDevices, "arpwatch": topicDevices,
	"openvpn": topicVPN, "charon": topicVPN, "wireguard": topicVPN, "ipsec": topicVPN, "tailscaled": topicVPN,
	"sshd": topicAccess, "sshd-session": topicAccess, "sshguard": topicAccess, "login": topicAccess, "sudo": topicAccess,
	upsProgram: topicPower, "upsd": topicPower, "upsdrvctl": topicPower, "usbhid-ups": topicPower, "snmp-ups": topicPower, "blazer_usb": topicPower, "nutdrv_qx": topicPower,
	"apcsmart": topicPower, "apcupsd": topicPower,
}

var (
	access   = regexp.MustCompile(`(?i)\b(login|logged (in|out)|user .* authenticated|authentication (error|failure))\b`)
	internet = regexp.MustCompile(`(?i)gateway|dyndns|dynamic dns|dns ?update|rc\.newwanip`)
	kernelIP = regexp.MustCompile(`(?i)\barp:|moved from .* to .* on`)

	serious  = regexp.MustCompile(`(?i)\b(error|errors|failed|failure|fatal|panic|critical|corrupt\w*|crashed|segmentation fault|exited on signal|no space left|battery is low|forced shutdown)\b`)
	unusual  = regexp.MustCompile(`(?i)\b(warn|warning|timeout|timed out|unreachable|denied|refused|rejected|invalid|cannot|could not|unable|no free leases|alarm|inactivity|attack|down|disconnected|omitting|on battery|unavailable|needs to be replaced|communications with .* lost)\b`)
	harmless = regexp.MustCompile(`(?i)\b(0|no) (error|failure|warning)s?\b|\b(errors?|failed|failures?) ?[:=] ?0\b`)

	// noise says nothing about the firewall and comes all the time.
	noise = regexp.MustCompile(`^(Exiting on signal|Now monitoring attacks)`)
)

// Firewall keeps the logs of the firewall.
type Firewall struct {
	store *store.Store
	power *Power
	log   *slog.Logger
	now   func() time.Time

	mu sync.Mutex
	// open are the entries that equal packets are still added to.
	open    map[store.Packets]*store.Packets
	cleaned time.Time
	// added counts the lines since then.
	added int
}

func NewFirewall(database *store.Store, power *Power, log *slog.Logger) *Firewall {
	return &Firewall{store: database, power: power, log: log, now: time.Now, open: map[store.Packets]*store.Packets{}}
}

// Receive adds what a report brings. It returns the time of the newest line
// that is known, so that the firewall does not send older ones again.
func (f *Firewall) Receive(report pfsense.Report) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	report.Log = newest(report.Log)
	for index := range report.Log {
		line := &report.Log[index]
		line.Program, line.Text = cut(line.Program, longestSource), cut(line.Text, longestText)
	}
	f.added += len(report.Log)
	var lines []store.FirewallLine
	changed := map[int64]*store.Packets{}
	for key, entry := range f.open {
		if len(report.Log) > 0 && !joins(entry, report.Log[0].Time) {
			delete(f.open, key)
		}
	}
	for _, line := range report.Log {
		if line.Program == pfsense.FilterProgram {
			if packet, ok := pfsense.ParsePacket(line.Text); ok {
				entry := f.add(line.Time, packet)
				changed[entry.Time] = entry
			}
		} else if line.Program != "cron" && !noise.MatchString(line.Text) {
			lines = append(lines, describe(line))
		}
	}
	list := make([]*store.Packets, 0, len(changed))
	for _, entry := range changed {
		list = append(list, entry)
	}
	if err := f.store.SavePackets(list); err != nil {
		return 0, err
	}
	if err := f.store.SaveFirewallLog(lines); err != nil {
		return 0, err
	}
	f.power.read(report.Log)
	if now := f.now(); now.Sub(f.cleaned) >= cleanEvery || f.added >= cleanAfter {
		f.cleaned, f.added = now, 0
		if err := f.store.CleanFirewall(now.Add(-keepPackets).UnixMicro(), now.Add(-keepFirewall).UnixMicro(), mostPackets, mostFirewall); err != nil {
			f.log.Error("cleaning the logs of the firewall", "error", err)
		}
	}
	known, err := f.store.LastFirewallTime()
	// After the clock of the firewall was wrong, new lines can seem to be old.
	if clock := report.Sent * 1000; known > clock+ahead.Microseconds() {
		known = clock
	}
	return known, err
}

// add returns the entry that the packet belongs to.
func (f *Firewall) add(at int64, packet pfsense.Packet) *store.Packets {
	key := store.Packets{
		Blocked: packet.Blocked, Incoming: packet.Incoming, Device: packet.Device, Protocol: packet.Protocol,
		Source: packet.Source, Target: packet.Target, TargetPort: packet.TargetPort, Rule: packet.Rule,
	}
	entry := f.open[key]
	if entry == nil || !joins(entry, at) {
		entry = new(key)
		entry.Time, entry.SourcePort = at, packet.SourcePort
		f.open[key] = entry
	}
	entry.Count++
	entry.Until = max(entry.Until, at)
	return entry
}

// joins tells whether a packet from this time can still be added to an entry.
func joins(entry *store.Packets, at int64) bool {
	return max(at-entry.Time, entry.Time-at) < together.Microseconds()
}

// describe finds out what a line is about and how serious it is.
func describe(line pfsense.Line) store.FirewallLine {
	entry := store.FirewallLine{LogLine: store.LogLine{Time: line.Time, Source: line.Program, Text: line.Text}, Topic: topicSystem}
	topic, known := programTopics[line.Program]
	switch {
	case known:
		entry.Topic = topic
	case access.MatchString(line.Text):
		entry.Topic = topicAccess
	case line.Program == "kernel" && kernelIP.MatchString(line.Text):
		entry.Topic = topicDevices
	case internet.MatchString(line.Program + " " + line.Text):
		entry.Topic = topicInternet
	case strings.Contains(strings.ToLower(line.Text), "openvpn"):
		entry.Topic = topicVPN
	}
	text := harmless.ReplaceAllString(line.Text, "")
	switch {
	case line.Level != nil:
		entry.Level = min(max(*line.Level, 0), everything)
	case serious.MatchString(text):
		entry.Level = levelError
	case unusual.MatchString(text):
		entry.Level = levelWarning
	case entry.Topic == topicAccess:
		entry.Level = levelNotice
	default:
		entry.Level = levelInfo
	}
	return entry
}

// Packets returns the newest matching entries first.
func (f *Firewall) Packets(query store.PacketQuery) ([]store.Packets, error) {
	return f.store.Packets(query)
}

// Totals sums up the firewall log of a period that ends now.
func (f *Firewall) Totals(period time.Duration) (store.PacketTotals, error) {
	return f.store.PacketTotals(f.now().Add(-period).UnixMicro(), mostCounted)
}

// Lines returns a part of the other logs.
func (f *Firewall) Lines(query store.LogQuery, topic string) ([]store.LogLine, error) {
	return f.store.FirewallLog(query, topic)
}

// Forget starts over for another firewall.
func (f *Firewall) Forget() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	clear(f.open)
	return f.store.ForgetFirewall()
}
