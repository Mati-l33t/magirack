// Package netswitch reads the ports of a managed network switch over SNMP. It
// only uses standard values, so it works with switches of many makers, and it
// leaves out what a switch does not offer.
package netswitch

import (
	"cmp"
	"context"
	"encoding/hex"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Mati-l33t/magirack/internal/snmp"
)

var ErrPorts = errors.New("the device answers, but it lists no switch ports")

const (
	sysDescr  = "1.3.6.1.2.1.1.1.0"
	sysUpTime = "1.3.6.1.2.1.1.3.0"
	sysName   = "1.3.6.1.2.1.1.5.0"

	ifDescr      = "1.3.6.1.2.1.2.2.1.2"
	ifType       = "1.3.6.1.2.1.2.2.1.3"
	ifSpeed      = "1.3.6.1.2.1.2.2.1.5"
	ifOperStatus = "1.3.6.1.2.1.2.2.1.8"
	ifIn         = "1.3.6.1.2.1.2.2.1.10"
	ifOut        = "1.3.6.1.2.1.2.2.1.16"
	ifHCIn       = "1.3.6.1.2.1.31.1.1.1.6"
	ifHCOut      = "1.3.6.1.2.1.31.1.1.1.10"
	ifHighSpeed  = "1.3.6.1.2.1.31.1.1.1.15"
	ifAlias      = "1.3.6.1.2.1.31.1.1.1.18"

	// Switches number their ports on their own, and these tables translate that.
	bridgePort     = "1.3.6.1.2.1.17.1.4.1.2"
	macPort        = "1.3.6.1.2.1.17.4.3.1.2"
	macPortByVLAN  = "1.3.6.1.2.1.17.7.1.2.2.1.2"
	neighbourName  = "1.0.8802.1.1.2.1.4.1.1.9"
	poeDetection   = "1.3.6.1.2.1.105.1.1.1.6"
	poePower       = "1.3.6.1.2.1.105.1.3.1.1.2"
	poeConsumption = "1.3.6.1.2.1.105.1.3.1.1.4"

	statusUp      = 1
	poeDelivering = 3

	macLength     = 6
	longestModel  = 60
	portsPerBlock = 8
)

// Layout is what rarely changes.
type Layout struct {
	Name  string
	Model string
	Ports []Port

	power []string
}

type Port struct {
	// Number counts from 1, like the print on the switch.
	Number int
	Fiber  bool
	// Name was given by the owner in the settings of the switch.
	Name string
	// Neighbour is how the device on the other end introduces itself.
	Neighbour string
	// Devices are the hardware addresses seen behind the port.
	Devices []string

	index string
	poe   string
}

// Reading holds values that change all the time.
type Reading struct {
	// Uptime is in seconds.
	Uptime float64
	Ports  map[int]State
	// PowerUsed and PowerTotal are the PoE power in watts.
	PowerUsed, PowerTotal *float64
}

type State struct {
	Up bool
	// Speed is in Mbit/s, or zero.
	Speed float64
	// Powered tells whether the port supplies PoE.
	Powered *bool
	// Received and Sent count bytes as the switch sees them.
	Received, Sent *float64
}

// ethernet are the interface types of real ports.
var ethernet = []float64{6, 62, 69, 117}

// Some switches list groups of ports with the type of a real one.
var virtual = regexp.MustCompile(`(?i)\b(lag|trunk|vlan|cpu|po|port-?channel|loopback)\b|^(lag|trunk|vlan|cpu|po)\d`)

// generic names tell nothing that the number does not.
var generic = regexp.MustCompile(`(?i)^(port|gigabit ?ethernet|ethernet|ge|gi|eth|g|p)?[ _-]*[\d/]*$`)

// ReadLayout finds out which ports there are and what is connected to them.
func ReadLayout(session *snmp.Session) (Layout, error) {
	values, err := session.Get(sysDescr, sysName)
	if err != nil {
		return Layout{}, err
	}
	interfaces, err := session.Walk(ifType, ifDescr)
	if err != nil {
		return Layout{}, err
	}
	// Everything else is extra, and small switches lack some of it.
	extra := func(root string) snmp.Values {
		found, err := session.Walk(root)
		if err != nil {
			return snmp.Values{}
		}
		return found
	}

	ports, byBridge := findPorts(interfaces, extra(bridgePort))
	if len(ports) == 0 {
		return Layout{}, ErrPorts
	}
	aliases, neighbours, poe := extra(ifAlias), extra(neighbourName), extra(poeDetection)
	devices := findDevices(extra(macPortByVLAN), macPortByVLAN, 1)
	if len(devices) == 0 {
		devices = findDevices(extra(macPort), macPort, 0)
	}
	for position := range ports {
		port := &ports[position]
		if name := strings.TrimSpace(aliases.Text(ifAlias + "." + port.index)); !generic.MatchString(name) && name != interfaces.Text(ifDescr+"."+port.index) {
			port.Name = name
		}
		for bridge, number := range byBridge {
			if number == port.Number {
				port.Devices = devices[bridge]
			}
		}
	}
	number := func(text string) *Port {
		found, err := strconv.Atoi(text)
		if err != nil || found < 1 || found > len(ports) {
			return nil
		}
		return &ports[found-1]
	}
	for index := range neighbours.Below(neighbourName) {
		// The index is a time, the port and a counter.
		if parts := strings.Split(index, "."); len(parts) == 3 {
			if port := number(parts[1]); port != nil {
				port.Neighbour = cmp.Or(port.Neighbour, strings.TrimSpace(neighbours.Text(neighbourName+"."+index)))
			}
		}
	}
	for index := range poe.Below(poeDetection) {
		if _, text, ok := strings.Cut(index, "."); ok {
			if port := number(text); port != nil {
				port.poe = poeDetection + "." + index
			}
		}
	}

	model, _, _ := strings.Cut(strings.TrimSpace(values.Text(sysDescr)), "\n")
	layout := Layout{Model: shorten(strings.TrimSpace(model)), Ports: ports}
	layout.Name = cmp.Or(strings.TrimSpace(values.Text(sysName)), layout.Model, "Switch")
	for group := range extra(poePower).Below(poePower) {
		layout.power = append(layout.power, group)
	}
	return layout, nil
}

func shorten(text string) string {
	if letters := []rune(text); len(letters) > longestModel {
		return string(letters[:longestModel]) + "…"
	}
	return text
}

// findPorts lists the real ports in the order of the switch, and returns which
// port belongs to a number in the address table.
func findPorts(interfaces, bridge snmp.Values) ([]Port, map[int]int) {
	type candidate struct {
		order int
		index string
	}
	var found []candidate
	add := func(order int, index string) {
		kind := interfaces.Number(ifType + "." + index)
		if kind != nil && slices.Contains(ethernet, *kind) && !virtual.MatchString(interfaces.Text(ifDescr+"."+index)) {
			found = append(found, candidate{order, index})
		}
	}
	for number := range bridge.Below(bridgePort) {
		order, err := strconv.Atoi(number)
		if index := bridge.Number(bridgePort + "." + number); err == nil && index != nil {
			add(order, strconv.Itoa(int(*index)))
		}
	}
	if len(found) == 0 {
		for index := range interfaces.Below(ifType) {
			if order, err := strconv.Atoi(index); err == nil {
				add(order, index)
			}
		}
	}
	slices.SortFunc(found, func(a, b candidate) int { return a.order - b.order })

	ports := make([]Port, len(found))
	byBridge := map[int]int{}
	copper := copperPorts(len(found))
	for position, entry := range found {
		ports[position] = Port{Number: position + 1, Fiber: position >= copper, index: entry.index}
		byBridge[entry.order] = position + 1
	}
	return ports, byBridge
}

// copperPorts guesses how many ports are for copper cables, because switches do
// not say it. Copper ports come in blocks of eight, and the few ports after
// them are for fiber modules.
func copperPorts(count int) int {
	if count < portsPerBlock {
		return count
	}
	return count - count%portsPerBlock
}

// findDevices reads an address table, whose index ends with the hardware
// address. The result is by the number that the switch uses for the port.
func findDevices(table snmp.Values, column string, prefix int) map[int][]string {
	devices := map[int][]string{}
	for index := range table.Below(column) {
		port := table.Number(column + "." + index)
		parts := strings.Split(index, ".")
		if port == nil || len(parts) != prefix+macLength {
			continue
		}
		address := make([]byte, macLength)
		valid := true
		for position, part := range parts[prefix:] {
			value, err := strconv.ParseUint(part, 10, 8)
			valid = valid && err == nil
			address[position] = byte(value)
		}
		text := hex.EncodeToString(address)
		// A device can be in several virtual networks.
		if number := int(*port); valid && !slices.Contains(devices[number], text) {
			devices[number] = append(devices[number], text)
		}
	}
	for _, found := range devices {
		slices.Sort(found)
	}
	return devices
}

// Read reads the changing values.
func Read(session *snmp.Session, layout Layout) (Reading, error) {
	oids := []string{sysUpTime}
	for _, group := range layout.power {
		oids = append(oids, poePower+"."+group, poeConsumption+"."+group)
	}
	for _, port := range layout.Ports {
		for _, column := range []string{ifOperStatus, ifHighSpeed, ifSpeed, ifHCIn, ifHCOut, ifIn, ifOut} {
			oids = append(oids, column+"."+port.index)
		}
		if port.poe != "" {
			oids = append(oids, port.poe)
		}
	}
	values, err := session.Get(oids...)
	if err != nil {
		return Reading{}, err
	}
	reading := Reading{Ports: map[int]State{}}
	if uptime := values.Number(sysUpTime); uptime != nil {
		// SNMP counts time in hundredths of a second.
		reading.Uptime = *uptime / 100
	}
	for _, group := range layout.power {
		reading.PowerTotal = sum(reading.PowerTotal, values.Number(poePower+"."+group))
		reading.PowerUsed = sum(reading.PowerUsed, values.Number(poeConsumption+"."+group))
	}
	for _, port := range layout.Ports {
		state := State{
			Received: cmp.Or(values.Number(ifHCIn+"."+port.index), values.Number(ifIn+"."+port.index)),
			Sent:     cmp.Or(values.Number(ifHCOut+"."+port.index), values.Number(ifOut+"."+port.index)),
		}
		status := values.Number(ifOperStatus + "." + port.index)
		state.Up = status != nil && *status == statusUp
		if speed := values.Number(ifHighSpeed + "." + port.index); speed != nil && *speed > 0 {
			state.Speed = *speed
		} else if speed := values.Number(ifSpeed + "." + port.index); speed != nil {
			state.Speed = *speed / 1e6
		}
		if detection := values.Number(port.poe); detection != nil {
			state.Powered = new(*detection == poeDelivering)
		}
		reading.Ports[port.Number] = state
	}
	return reading, nil
}

func sum(total, value *float64) *float64 {
	if total == nil || value == nil {
		return cmp.Or(total, value)
	}
	return new(*total + *value)
}

// Test checks that a device answers like a switch.
func Test(ctx context.Context, connection snmp.Connection) error {
	session, err := snmp.Open(ctx, connection)
	if err != nil {
		return err
	}
	defer session.Close()
	interfaces, err := session.Walk(ifType, ifDescr)
	if err != nil {
		return err
	}
	bridge, err := session.Walk(bridgePort)
	if err != nil {
		return err
	}
	if ports, _ := findPorts(interfaces, bridge); len(ports) == 0 {
		return ErrPorts
	}
	return nil
}
