package monitor

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Mati-l33t/magirack/internal/pfsense"
)

const (
	// silence is how long the reports of the firewall may stay away.
	silence = 5 * time.Minute
	// noticeLength limits how much of a message is in the title of an alert.
	noticeLength = 80
	// restarted is how long a start without a shutdown before it is mentioned.
	restarted = 24 * time.Hour

	pageFirewallVPN    = "/firewall/vpn"
	pageFirewallSystem = "/firewall/system"
)

// FirewallDetails are what only the program on the firewall can tell.
type FirewallDetails struct {
	// Time is when the last report arrived, or zero before the first one.
	Time float64 `json:"time"`
	// Silent is true when the reports stopped. The other values are then old.
	Silent bool `json:"silent"`
	// Waiting is true until the first state after a start of MagiRack.
	Waiting      bool             `json:"waiting"`
	Gateways     []Gateway        `json:"gateways"`
	DynamicNames []DynamicName    `json:"dynamicNames"`
	Tunnels      []pfsense.Tunnel `json:"tunnels"`
	Temperature  *float64         `json:"temperature"`
	Notices      []pfsense.Notice `json:"notices"`
	// NewVersion is empty when pfSense is up to date, or has not looked yet.
	NewVersion string `json:"newVersion"`
	// Checked is when pfSense last looked for a new version, or zero.
	Checked int64 `json:"checked"`
	// Unclean is true when pfSense went off without a shutdown before it started.
	Unclean bool `json:"unclean"`

	services []HostService
	stopped  []string
}

// Gateway is a way to the internet or into a tunnel.
type Gateway struct {
	Name string `json:"name"`
	// Network is the name of the interface.
	Network string `json:"network"`
	Address string `json:"address"`
	Monitor string `json:"monitor"`
	Default bool   `json:"default"`
	Health  Health `json:"health"`
	// Status puts the health in a few words.
	Status string `json:"status"`
	// Delay is in milliseconds and Loss is from 0 to 1. They are nil until pfSense has measured them.
	Delay *float64 `json:"delay"`
	Loss  *float64 `json:"loss"`
}

// DynamicName is a name that the firewall keeps pointed at its own address.
type DynamicName struct {
	Host     string `json:"host"`
	Provider string `json:"provider"`
	Address  string `json:"address"`
	// Current is the address that it should have, or empty when that is not known.
	Current string `json:"current"`
	// Updated is when the provider last got an address, or zero.
	Updated int64  `json:"updated"`
	Health  Health `json:"health"`
	Status  string `json:"status"`
}

// FirewallNames are the names for what the logs only know as numbers.
type FirewallNames struct {
	// Devices are the names of devices by their address.
	Devices map[string]string
	// Networks are the names of the interfaces, and Rules those of the rules.
	Networks, Rules map[string]string
}

// reports keeps what the program on the firewall has sent.
type reports struct {
	mu sync.Mutex
	// expected is true when the owner has installed the program.
	expected bool
	// started is when the waiting for the first report began.
	started time.Time
	// at is when the last report arrived, and readAt when the last state did.
	at, readAt time.Time
	state      *pfsense.State
	details    *FirewallDetails
	ups        *UPS
	leases     []pfsense.Lease
	names      FirewallNames
}

// reset starts over, for example for another firewall.
func (r *reports) reset(expected bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.expected, r.started, r.at, r.readAt = expected, time.Now(), time.Time{}, time.Time{}
	r.state, r.details, r.ups, r.leases, r.names = nil, nil, nil, nil, FirewallNames{}
}

// arrived notes a sign of life. The state is nil when the report has none. It
// returns whether a state is known.
func (r *reports) arrived(state *pfsense.State) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.expected, r.at = true, time.Now()
	if state == nil {
		return r.details != nil
	}
	if !state.Readable() {
		// The firewall tries again by itself.
		return true
	}
	state.KeepUnread(r.state)
	r.state, r.readAt = state, r.at
	r.details, r.ups, r.leases = readState(state), r.ups.followFirewall(state.UPS), state.Leases
	r.names = FirewallNames{Networks: map[string]string{}, Rules: map[string]string{}}
	for _, network := range state.Interfaces {
		r.names.Networks[network.Device] = network.Name
	}
	for _, rule := range state.Rules {
		r.names.Rules[rule.ID] = rule.Name
	}
	return true
}

// complete adds the details to what the firewall tells over SNMP.
func (r *reports) complete(firewall *Firewall) *Firewall {
	r.mu.Lock()
	defer r.mu.Unlock()
	if firewall == nil || !r.expected {
		return firewall
	}
	details := FirewallDetails{Waiting: true, Gateways: []Gateway{}, DynamicNames: []DynamicName{}, Tunnels: []pfsense.Tunnel{}, Notices: []pfsense.Notice{}}
	complete := *firewall
	if r.details != nil {
		details = *r.details
		if len(details.services) > 0 {
			complete.Services = details.services
		}
	}
	last := r.started
	if !r.at.IsZero() {
		last, details.Time = r.at, float64(r.at.UnixMilli())/1000
	}
	details.Silent = time.Since(last) > silence || r.details != nil && time.Since(r.readAt) > silence
	complete.Details = &details
	return &complete
}

// battery returns the UPS of the firewall, or nil when there is none.
func (r *reports) battery(firewall *Firewall) *UPS {
	r.mu.Lock()
	defer r.mu.Unlock()
	if firewall == nil || firewall.Details == nil || r.ups == nil {
		return nil
	}
	ups := *r.ups
	if firewall.Details.Silent {
		ups.Problem = &Problem{Title: titleUPSSilent, Since: firewall.Details.Time}
	}
	return &ups
}

// ReceiveReport takes what the program on the firewall has sent. It returns
// false while there was no state yet, for example after a restart.
func (s *Service) ReceiveReport(state *pfsense.State) bool {
	return s.firewall.reports.arrived(state)
}

// FirewallNames collects the names for the addresses and numbers in the firewall log.
func (s *Service) FirewallNames() FirewallNames {
	names := FirewallNames{Devices: map[string]string{}, Networks: map[string]string{}, Rules: map[string]string{}}
	for _, device := range s.SeenDevices() {
		if device.Name != "" {
			names.Devices[device.Address] = device.Name
		}
	}
	if firewall := s.firewall.current(); firewall != nil {
		for _, network := range firewall.Networks {
			names.Networks[network.Device] = network.Name
			for _, address := range network.Addresses {
				names.Devices[address] = "pfSense"
			}
		}
	}
	known := &s.firewall.reports
	known.mu.Lock()
	defer known.mu.Unlock()
	for device, name := range known.names.Networks {
		names.Networks[device] = name
	}
	if known.names.Rules != nil {
		names.Rules = known.names.Rules
	}
	return names
}

func readState(state *pfsense.State) *FirewallDetails {
	details := &FirewallDetails{
		Gateways: []Gateway{}, DynamicNames: []DynamicName{}, Tunnels: append([]pfsense.Tunnel{}, state.Tunnels...),
		Notices: append([]pfsense.Notice{}, state.Notices...), NewVersion: state.Update.Version, Checked: state.Update.Checked,
		Unclean: state.Start.Unclean,
	}
	for _, gateway := range state.Gateways {
		details.Gateways = append(details.Gateways, readGateway(gateway))
	}
	slices.SortStableFunc(details.Gateways, func(a, b Gateway) int {
		return cmp.Compare(rank(a.Default), rank(b.Default))
	})
	for _, name := range state.DynamicDNS {
		if name.Enabled {
			details.DynamicNames = append(details.DynamicNames, readName(name))
		}
	}
	for index := range details.Tunnels {
		if details.Tunnels[index].Peers == nil {
			details.Tunnels[index].Peers = []pfsense.Peer{}
		}
	}
	for _, temperature := range state.Temperatures {
		if details.Temperature == nil || temperature.Value > *details.Temperature {
			details.Temperature = new(temperature.Value)
		}
	}
	for _, service := range state.Services {
		name := cmp.Or(service.Description, service.Name)
		entry := HostService{Name: name, Description: service.Name, State: "running"}
		if !service.Running {
			entry.State = "off"
			if service.Enabled {
				entry.State = "failed"
				details.stopped = append(details.stopped, name)
			}
		}
		details.services = append(details.services, entry)
	}
	slices.SortStableFunc(details.services, func(a, b HostService) int {
		return cmp.Or(cmp.Compare(rank(a.State == "failed"), rank(b.State == "failed")), strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)))
	})
	return details
}

// rank puts what is true first.
func rank(first bool) int {
	if first {
		return 0
	}
	return 1
}

func readGateway(from pfsense.Gateway) Gateway {
	gateway := Gateway{
		Name: from.Name, Network: from.Interface, Address: from.Address, Monitor: from.Monitor, Default: from.Default,
		Health: HealthOK, Status: "Online", Delay: from.Delay,
	}
	if from.Loss != nil {
		gateway.Loss = new(*from.Loss / 100)
	}
	state := func(health Health, status string) { gateway.Health, gateway.Status = health, status }
	switch {
	case from.Down:
		state(HealthUnknown, "Marked as down")
	case !from.Watched:
		state(HealthUnknown, "Not monitored")
	case from.Delay == nil || from.Loss == nil:
		state(HealthUnknown, "Not measured yet")
	case *from.Loss >= 100:
		state(HealthFailed, "Does not answer")
	case *from.Loss >= from.LossLimits[1]:
		state(HealthFailed, "Loses many packets")
	case *from.Delay >= from.DelayLimits[1]:
		state(HealthFailed, "Very slow")
	case *from.Loss >= from.LossLimits[0]:
		state(HealthWarning, "Loses packets")
	case *from.Delay >= from.DelayLimits[0]:
		state(HealthWarning, "Slow")
	}
	return gateway
}

func readName(from pfsense.DynamicName) DynamicName {
	name := DynamicName{
		Host: from.Host, Provider: from.Provider, Address: from.Address, Current: from.Current, Updated: from.Updated,
		Health: HealthOK, Status: "Up to date",
	}
	switch {
	case from.Address == "" || from.Address == "0.0.0.0" || from.Address == "::":
		name.Address, name.Health, name.Status = "", HealthWarning, "Never updated"
	case from.Current == "":
		name.Health, name.Status = HealthUnknown, "Updated"
	case from.Address != from.Current:
		name.Health, name.Status = HealthWarning, "Old address"
	}
	return name
}

// detailsAttention lists what the owner should look at in the reports.
func detailsAttention(firewall *Firewall, f *finder) {
	if firewall == nil || firewall.Problem != nil || firewall.Details == nil {
		return
	}
	details := firewall.Details
	if details.Silent {
		f.add("firewall-reports", HealthWarning, pageFirewall, "pfSense no longer sends its logs")
		return
	}
	for _, gateway := range details.Gateways {
		if gateway.Health != HealthWarning && gateway.Health != HealthFailed {
			continue
		}
		name := gateway.Name
		if gateway.Network != "" {
			name = gateway.Network
		}
		item := f.add("firewall-gateway:"+gateway.Name, gateway.Health, pageFirewall, "The connection %s ", name)
		switch {
		case *gateway.Loss >= 1:
			item.Title += "is down"
		case strings.HasPrefix(gateway.Status, "Loses"):
			item.Title += fmt.Sprintf("loses %.0f%% of its packets", *gateway.Loss*100)
			item.Value = *gateway.Loss
		default:
			item.Title += fmt.Sprintf("is slow (%.0f ms)", *gateway.Delay)
			item.Value = *gateway.Delay
		}
	}
	for _, name := range details.DynamicNames {
		if name.Health == HealthWarning {
			title := "%s points to an old address"
			if name.Address == "" {
				title = "The dynamic DNS name %s was never updated"
			}
			f.add("firewall-name:"+name.Host, HealthWarning, pageFirewall, title, name.Host)
		}
	}
	if details.Unclean && firewall.Uptime > 0 && firewall.Uptime < restarted.Seconds() {
		f.add("firewall-start", HealthWarning, pageFirewallSystem, "pfSense went off without a shutdown and started again")
	}
	if firewall.Uptime > startingTime.Seconds() {
		f.addList("firewall-services", HealthFailed, pageFirewallSystem, "Service stopped", details.stopped)
		var apart []string
		for _, tunnel := range details.Tunnels {
			// The service is mentioned already when it does not run at all.
			if !tunnel.Serves && len(tunnel.Peers) == 0 && !slices.ContainsFunc(details.stopped, func(name string) bool { return strings.HasSuffix(name, ": "+tunnel.Name) }) {
				apart = append(apart, tunnel.Name)
			}
		}
		f.addList("firewall-vpn", HealthWarning, pageFirewallVPN, "VPN not connected", apart)
	}
	if temperature := details.Temperature; temperature != nil {
		limit := float64(f.rules.Processor)
		if f.raised["firewall-heat"] {
			limit -= degreesBelow
		}
		if *temperature >= limit {
			f.add("firewall-heat", HealthWarning, pageFirewallSystem, "pfSense is at %.0f °C", *temperature).Value = *temperature
		}
	}
	if count := len(details.Notices); count > 0 {
		text := []rune(details.Notices[count-1].Text)
		if len(text) > noticeLength {
			text = append(text[:noticeLength], '…')
		}
		f.add("firewall-notice", HealthWarning, pageFirewallSystem, "pfSense says: %s", string(text)).Value = float64(count)
	}
}
