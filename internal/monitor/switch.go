package monitor

import (
	"context"
	"log/slog"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/Mati-l33t/magirack/internal/netswitch"
	"github.com/Mati-l33t/magirack/internal/snmp"
)

const (
	// switchInterval is longer because small switches answer slowly.
	switchInterval = 5 * time.Second

	pageSwitch = "/switch"

	// neighboursFile lists the devices that this computer talks to.
	neighboursFile = "/proc/net/arp"
)

// Switch is the state of a network switch.
type Switch struct {
	Name   string       `json:"name"`
	Model  string       `json:"model"`
	Uptime float64      `json:"uptime"`
	Ports  []SwitchPort `json:"ports"`
	// PowerUsed and PowerTotal are the PoE power in watts.
	PowerUsed  *float64 `json:"powerUsed"`
	PowerTotal *float64 `json:"powerTotal"`

	// Problem is set while the switch cannot be reached. The other values are
	// then the last known ones.
	Problem *Problem `json:"problem"`

	// neighbours are IP addresses by hardware address.
	neighbours map[string]string
}

type SwitchPort struct {
	Number int `json:"number"`
	// Kind is "copper" or "fiber".
	Kind string `json:"kind"`
	// Speed is in Mbit/s, zero when unknown, and nil without a link.
	Speed *float64 `json:"speed"`
	// Device names what is connected, as far as anything is known about it.
	Device *string `json:"device"`
	// Rack is set when the port leads to a device in the rack: "nas", "firewall"
	// or a server, as in "server/1.pve".
	Rack string `json:"rack"`
	// Devices is the number of devices seen behind the port.
	Devices int `json:"devices"`
	// Powered is nil when the switch does not tell whether it supplies PoE.
	Powered *bool `json:"powered"`
	// Received and Sent are in Mbit/s, seen from the connected device.
	Received *float64 `json:"received"`
	Sent     *float64 `json:"sent"`

	hardware []string
}

type switchWatcher struct {
	follower[Switch]
}

func newSwitchWatcher(log *slog.Logger) *switchWatcher {
	return &switchWatcher{follower[Switch]{
		name: "the switch", log: log,
		describe: func(error) string { return "The network switch does not respond" },
		problem:  func(state *Switch) **Problem { return &state.Problem },
	}}
}

// connect replaces the switch. Without a connection it only disconnects.
func (w *switchWatcher) connect(connection *snmp.Connection) {
	if connection == nil {
		w.disconnect()
		return
	}
	w.follow(&Switch{Ports: []SwitchPort{}}, func(ctx context.Context) error { return w.watch(ctx, *connection) })
}

func (w *switchWatcher) watch(ctx context.Context, connection snmp.Connection) error {
	session, err := snmp.Open(ctx, connection)
	if err != nil {
		return err
	}
	defer session.Close()
	ticker := time.NewTicker(switchInterval)
	defer ticker.Stop()

	var layout netswitch.Layout
	var layoutDue time.Time
	var neighbours map[string]string
	var rates switchRates
	for {
		if time.Now().After(layoutDue) {
			if layout, err = netswitch.ReadLayout(session); err != nil {
				return err
			}
			table, _ := os.ReadFile(neighboursFile)
			neighbours = parseNeighbours(string(table))
			layoutDue = time.Now().Add(layoutInterval)
		}
		reading, err := netswitch.Read(session, layout)
		if err != nil {
			return err
		}
		state := rates.state(time.Now(), layout, reading)
		state.neighbours = neighbours
		w.receive(state)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

// parseNeighbours reads the format of /proc/net/arp.
func parseNeighbours(table string) map[string]string {
	neighbours := map[string]string{}
	for line := range strings.Lines(table) {
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		if hardware := strings.ReplaceAll(fields[3], ":", ""); len(hardware) == 12 && hardware != "000000000000" {
			neighbours[strings.ToLower(hardware)] = fields[0]
		}
	}
	return neighbours
}

// switchRates turns counters into speeds.
type switchRates struct {
	at     time.Time
	before map[int]netswitch.State
}

func (r *switchRates) state(at time.Time, layout netswitch.Layout, reading netswitch.Reading) *Switch {
	state := &Switch{
		Name: layout.Name, Model: layout.Model, Uptime: reading.Uptime, Ports: []SwitchPort{},
		PowerUsed: reading.PowerUsed, PowerTotal: reading.PowerTotal,
	}
	speed := func(before, after *float64) *float64 {
		if before == nil || after == nil {
			return nil
		}
		return toMegabits(growth(*before, *after, at.Sub(r.at)))
	}
	for _, entry := range layout.Ports {
		now, before := reading.Ports[entry.Number], r.before[entry.Number]
		port := SwitchPort{Number: entry.Number, Kind: "copper", Powered: now.Powered, Devices: len(entry.Devices), hardware: entry.Devices}
		if entry.Fiber {
			port.Kind = "fiber"
		}
		if now.Up {
			port.Speed = new(now.Speed)
			// What the switch sends is what the device receives.
			port.Received, port.Sent = speed(before.Sent, now.Sent), speed(before.Received, now.Received)
		}
		if name := entry.Name; name != "" {
			port.Device = &name
		} else if name := entry.Neighbour; name != "" {
			port.Device = &name
		}
		state.Ports = append(state.Ports, port)
	}
	r.at, r.before = at, reading.Ports
	return state
}

// rackDevice is a connected device whose address is known.
type rackDevice struct {
	id, name, address string
	// page is empty for devices that need no link.
	page string
}

// identify returns the switch with names for its ports, taken from the devices
// that MagiRack is connected to and from the addresses the firewall knows.
func (s *Switch) identify(rack []rackDevice, firewall *Firewall) *Switch {
	if s == nil {
		return nil
	}
	addressOf := func(hardware string) string {
		if address, ok := s.neighbours[hardware]; ok || firewall == nil {
			return address
		}
		return firewall.neighbours[hardware]
	}
	identified := *s
	identified.Ports = make([]SwitchPort, len(s.Ports))
	for position, port := range s.Ports {
		var names []string
		for _, hardware := range port.hardware {
			address := addressOf(hardware)
			for _, device := range rack {
				if address != "" && device.address == address {
					// A server can be known by several addresses.
					if !slices.Contains(names, device.name) {
						names = append(names, device.name)
					}
					if port.Rack == "" {
						port.Rack = device.id
					}
				}
			}
			if address != "" && len(port.hardware) == 1 && len(names) == 0 {
				names = append(names, address)
			}
		}
		if port.Device == nil && len(names) > 0 {
			port.Device = new(strings.Join(names, ", "))
		}
		identified.Ports[position] = port
	}
	return &identified
}

// rackDevices lists the devices of a sample together with their addresses.
func rackDevices(sample Sample) []rackDevice {
	var devices []rackDevice
	for _, host := range sample.Hosts {
		for _, address := range host.addresses {
			devices = append(devices, rackDevice{host.device(), host.Name, address, host.page()})
		}
	}
	if sample.NAS != nil {
		devices = append(devices, rackDevice{"nas", sample.NAS.Name, sample.NAS.address, pageNAS})
	}
	for _, server := range sample.Dockers {
		devices = append(devices, rackDevice{server.Source(), server.Name, server.address, server.page()})
	}
	if sample.Firewall != nil {
		devices = append(devices, rackDevice{"firewall", sample.Firewall.Name, sample.Firewall.address, ""})
	}
	return devices
}

func switchAttention(state *Switch, f *finder) {
	if state != nil && state.Problem != nil {
		f.add("switch", HealthFailed, pageSwitch, "%s", state.Problem.Title)
	}
}
