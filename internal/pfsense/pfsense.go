// Package pfsense reads the state of a pfSense firewall over its built-in SNMP
// service, which cannot change anything.
package pfsense

import (
	"cmp"
	"context"
	"encoding/hex"
	"errors"
	"net"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Mati-l33t/magirack/internal/snmp"
)

var ErrModules = errors.New("the device answers, but it is no pfSense or some SNMP modules are off")

const (
	sysDescr       = "1.3.6.1.2.1.1.1.0"
	sysName        = "1.3.6.1.2.1.1.5.0"
	hrSystemUptime = "1.3.6.1.2.1.25.1.1.0"
	processorLoad  = "1.3.6.1.2.1.25.3.3.1.2"
	programName    = "1.3.6.1.2.1.25.4.2.1.2"

	mountPoint   = "1.3.6.1.2.1.25.3.8.1.2"
	mountStorage = "1.3.6.1.2.1.25.3.8.1.7"
	storageUnit  = "1.3.6.1.2.1.25.2.3.1.4"
	storageSize  = "1.3.6.1.2.1.25.2.3.1.5"
	storageUsed  = "1.3.6.1.2.1.25.2.3.1.6"

	// The host resources only count active memory, so these come from the UCD module, in kilobytes.
	memoryTotal    = "1.3.6.1.4.1.2021.4.5.0"
	memoryFree     = "1.3.6.1.4.1.2021.4.6.0"
	memoryReusable = "1.3.6.1.4.1.2021.4.15.0"

	ifDescr      = "1.3.6.1.2.1.2.2.1.2"
	ifOperStatus = "1.3.6.1.2.1.2.2.1.8"
	ifInErrors   = "1.3.6.1.2.1.2.2.1.14"
	ifOutErrors  = "1.3.6.1.2.1.2.2.1.20"
	ifHCIn       = "1.3.6.1.2.1.31.1.1.1.6"
	ifHCOut      = "1.3.6.1.2.1.31.1.1.1.10"
	ifHighSpeed  = "1.3.6.1.2.1.31.1.1.1.15"
	ifAlias      = "1.3.6.1.2.1.31.1.1.1.18"

	addressInterface = "1.3.6.1.2.1.4.20.1.2"
	neighbourMAC     = "1.3.6.1.2.1.4.22.1.2"
	// defaultRoute is the interface column for the destination 0.0.0.0.
	defaultRoute = "1.3.6.1.2.1.4.24.4.1.5.0.0.0.0"

	pfRunning     = "1.3.6.1.4.1.12325.1.200.1.1.1.0"
	pfStates      = "1.3.6.1.4.1.12325.1.200.1.3.1.0"
	pfNewStates   = "1.3.6.1.4.1.12325.1.200.1.3.3.0"
	pfStatesLimit = "1.3.6.1.4.1.12325.1.200.1.5.1.0"
	pfName        = "1.3.6.1.4.1.12325.1.200.1.8.2.1.2"
	pfBlocked4    = "1.3.6.1.4.1.12325.1.200.1.8.2.1.12"
	pfBlocked6    = "1.3.6.1.4.1.12325.1.200.1.8.2.1.20"
)

// Layout is what rarely changes.
type Layout struct {
	Name    string
	Version string
	// Interfaces has the one with internet access first.
	Interfaces []Interface
	// Neighbours are the IP addresses of devices by their hardware address.
	Neighbours map[string]string
	// Devices are the ones in the own networks, sorted by address.
	Devices []Device
	// Services are the names of known services that are running.
	Services []string
	// Disk is nil when the firewall does not tell.
	Disk *Space

	processors []string
}

// Device is something that pfSense has talked to recently.
type Device struct {
	Address string
	// Hardware is written like "02:00:5e:10:00:01".
	Hardware string
	// Network is the name of its interface.
	Network string
}

// Space is in bytes.
type Space struct {
	Used, Total float64
}

type Interface struct {
	Name string
	// Device is the name in the system, for example "igb0".
	Device    string
	Addresses []string
	// Internet is true for the interface of the default route.
	Internet bool
	// Neighbours is the number of devices seen in this network.
	Neighbours int

	index string
	// blocked are the counters of refused packets.
	blocked []string
}

// Reading holds values that change all the time. Counters only grow.
type Reading struct {
	// Uptime is in seconds.
	Uptime float64
	// Processor goes from 0 to 1 and is an average over one minute.
	Processor   *float64
	States      float64
	StatesLimit float64
	// NewStates counts all connections since the start.
	NewStates *float64
	Memory    *Space
	// Blocked counts packets that were refused when they came in.
	Blocked  map[string]float64
	Traffic  map[string]Traffic
	Networks map[string]Network
}

// Traffic counts bytes.
type Traffic struct {
	Received, Sent float64
}

type Network struct {
	Up bool
	// Speed is in Mbit/s, or zero.
	Speed float64
	// Errors counts damaged packets since the start.
	Errors float64
}

// services are the programs that say something to the owner.
var services = map[string]string{
	"avahi-daemon": "Avahi",
	"charon":       "IPsec",
	"dhcpd":        "DHCP server",
	"dnsmasq":      "DNS forwarder",
	"dpinger":      "Gateway monitoring",
	"haproxy":      "HAProxy",
	"kea-dhcp4":    "DHCP server",
	"kea-dhcp6":    "DHCPv6 server",
	"lighttpd_pfb": "pfBlockerNG",
	"miniupnpd":    "UPnP",
	"named":        "BIND",
	"ntopng":       "ntopng",
	"ntpd":         "Time server",
	"openvpn":      "OpenVPN",
	"radiusd":      "FreeRADIUS",
	"radvd":        "Router advertisements",
	"snort":        "Snort",
	"squid":        "Squid",
	"sshd":         "SSH",
	"suricata":     "Suricata",
	"syslogd":      "System log",
	"tailscaled":   "Tailscale",
	"unbound":      "DNS resolver",
	"upsd":         "UPS",
}

var version = regexp.MustCompile(`\d+\.\d+(\.\d+)?(-\w+)?`)

// ReadLayout finds out which interfaces there are.
func ReadLayout(session *snmp.Session) (Layout, error) {
	general, err := session.Get(sysDescr, sysName, pfRunning)
	if err != nil {
		return Layout{}, err
	}
	if general.Number(pfRunning) == nil {
		return Layout{}, ErrModules
	}
	tables, err := session.Walk(ifDescr, ifAlias, addressInterface, neighbourMAC, defaultRoute, processorLoad, pfName)
	if err != nil {
		return Layout{}, err
	}
	// Without these the page only shows less.
	extra, err := session.Walk(mountPoint, mountStorage, programName)
	if err != nil {
		extra = snmp.Values{}
	}
	layout := Layout{
		Name: general.Text(sysName), Version: version.FindString(general.Text(sysDescr)), Neighbours: map[string]string{},
		Services: runningServices(extra), Disk: disk(session, extra),
	}

	addresses := map[string][]string{}
	own := map[string]bool{}
	for address := range tables.Below(addressInterface) {
		if index := tables.Number(addressInterface + "." + address); index != nil {
			key := strconv.Itoa(int(*index))
			addresses[key] = append(addresses[key], address)
			own[address] = true
		}
	}
	neighbours := map[string]map[string]bool{}
	devices := map[string][]Device{}
	for position := range tables.Below(neighbourMAC) {
		index, address, _ := strings.Cut(position, ".")
		if !own[address] {
			if neighbours[index] == nil {
				neighbours[index] = map[string]bool{}
			}
			hardware := tables.Bytes(neighbourMAC + "." + position)
			neighbours[index][string(hardware)] = true
			layout.Neighbours[hex.EncodeToString(hardware)] = address
			devices[index] = append(devices[index], Device{Address: address, Hardware: net.HardwareAddr(hardware).String()})
		}
	}
	for index := range tables.Below(ifDescr) {
		device := tables.Text(ifDescr + "." + index)
		alias := tables.Text(ifAlias + "." + index)
		if internal(device) || alias == "" && len(addresses[index]) == 0 {
			continue
		}
		slices.Sort(addresses[index])
		layout.Interfaces = append(layout.Interfaces, Interface{
			Name: cmp.Or(alias, device), Device: device, Addresses: addresses[index], Neighbours: len(neighbours[index]), index: index,
		})
	}
	slices.SortFunc(layout.Interfaces, func(a, b Interface) int { return strings.Compare(a.Name, b.Name) })
	if position := internet(layout.Interfaces, tables); position >= 0 {
		found := layout.Interfaces[position]
		found.Internet = true
		layout.Interfaces = slices.Insert(slices.Delete(layout.Interfaces, position, position+1), 0, found)
	}
	for position := range layout.Interfaces {
		entry := &layout.Interfaces[position]
		for index := range tables.Below(pfName) {
			if tables.Text(pfName+"."+index) == entry.Device {
				entry.blocked = []string{pfBlocked4 + "." + index, pfBlocked6 + "." + index}
			}
		}
		if !entry.Internet {
			for _, device := range devices[entry.index] {
				device.Network = entry.Name
				layout.Devices = append(layout.Devices, device)
			}
		}
	}
	slices.SortFunc(layout.Devices, func(a, b Device) int {
		first, _ := netip.ParseAddr(a.Address)
		second, _ := netip.ParseAddr(b.Address)
		return first.Compare(second)
	})
	for index := range tables.Below(processorLoad) {
		layout.processors = append(layout.processors, processorLoad+"."+index)
	}
	return layout, nil
}

func runningServices(tables snmp.Values) []string {
	var names []string
	for index := range tables.Below(programName) {
		if name := services[tables.Text(programName+"."+index)]; name != "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// disk reads the file system that pfSense is installed on.
func disk(session *snmp.Session, tables snmp.Values) *Space {
	for index := range tables.Below(mountPoint) {
		storage := tables.Number(mountStorage + "." + index)
		if storage == nil || tables.Text(mountPoint+"."+index) != "/" {
			continue
		}
		position := "." + strconv.Itoa(int(*storage))
		values, err := session.Get(storageUnit+position, storageSize+position, storageUsed+position)
		if err != nil {
			return nil
		}
		unit, size, used := values.Number(storageUnit+position), values.Number(storageSize+position), values.Number(storageUsed+position)
		if unit == nil || size == nil || used == nil || *size <= 0 {
			return nil
		}
		return &Space{Used: *used * *unit, Total: *size * *unit}
	}
	return nil
}

// internal tells whether an interface has nothing to do with a network.
func internal(device string) bool {
	return slices.ContainsFunc([]string{"lo", "pflog", "pfsync", "enc"}, func(prefix string) bool {
		number, found := strings.CutPrefix(device, prefix)
		_, err := strconv.Atoi(number)
		return found && err == nil
	})
}

// internet finds the interface of the default route, and otherwise the one
// that looks most like it.
func internet(interfaces []Interface, tables snmp.Values) int {
	for route := range tables.Below(defaultRoute) {
		if index := tables.Number(defaultRoute + "." + route); index != nil {
			if position := slices.IndexFunc(interfaces, func(entry Interface) bool { return entry.index == strconv.Itoa(int(*index)) }); position >= 0 {
				return position
			}
		}
	}
	if position := slices.IndexFunc(interfaces, func(entry Interface) bool { return strings.HasPrefix(strings.ToUpper(entry.Name), "WAN") }); position >= 0 {
		return position
	}
	return slices.IndexFunc(interfaces, func(entry Interface) bool {
		return slices.ContainsFunc(entry.Addresses, func(text string) bool {
			address, err := netip.ParseAddr(text)
			return err == nil && address.IsGlobalUnicast() && !address.IsPrivate()
		})
	})
}

// Read reads the changing values. The maps use the device names as keys.
func Read(session *snmp.Session, layout Layout) (Reading, error) {
	oids := []string{hrSystemUptime, pfStates, pfStatesLimit, pfNewStates, memoryTotal, memoryFree, memoryReusable}
	oids = append(oids, layout.processors...)
	for _, entry := range layout.Interfaces {
		oids = append(oids, entry.blocked...)
		for _, column := range []string{ifHCIn, ifHCOut, ifOperStatus, ifHighSpeed, ifInErrors, ifOutErrors} {
			oids = append(oids, column+"."+entry.index)
		}
	}
	values, err := session.Get(oids...)
	if err != nil {
		return Reading{}, err
	}
	number := func(oid string) float64 {
		if value := values.Number(oid); value != nil {
			return *value
		}
		return 0
	}
	reading := Reading{
		// SNMP counts time in hundredths of a second.
		Uptime: number(hrSystemUptime) / 100, States: number(pfStates), StatesLimit: number(pfStatesLimit),
		NewStates: values.Number(pfNewStates), Memory: memory(values), Blocked: map[string]float64{}, Traffic: map[string]Traffic{}, Networks: map[string]Network{},
	}
	if len(layout.processors) > 0 {
		load := 0.0
		for _, oid := range layout.processors {
			load += number(oid)
		}
		reading.Processor = new(load / float64(len(layout.processors)) / 100)
	}
	for _, entry := range layout.Interfaces {
		reading.Traffic[entry.Device] = Traffic{number(ifHCIn + "." + entry.index), number(ifHCOut + "." + entry.index)}
		reading.Networks[entry.Device] = Network{
			Up: number(ifOperStatus+"."+entry.index) == 1, Speed: number(ifHighSpeed + "." + entry.index),
			Errors: number(ifInErrors+"."+entry.index) + number(ifOutErrors+"."+entry.index),
		}
		for _, oid := range entry.blocked {
			reading.Blocked[entry.Device] += number(oid)
		}
	}
	return reading, nil
}

// memory counts like the dashboard of pfSense: what can be reused at once is not in use.
func memory(values snmp.Values) *Space {
	total, free, reusable := values.Number(memoryTotal), values.Number(memoryFree), values.Number(memoryReusable)
	if total == nil || free == nil || reusable == nil || *total <= 0 {
		return nil
	}
	return &Space{Used: max(0, *total-*free-*reusable) * 1024, Total: *total * 1024}
}

// Test checks that a device answers like pfSense.
func Test(ctx context.Context, connection snmp.Connection) error {
	session, err := snmp.Open(ctx, connection)
	if err != nil {
		return err
	}
	defer session.Close()
	_, err = ReadLayout(session)
	return err
}
