package monitor

import (
	"net"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/Mati-l33t/magirack/internal/sensors"
)

// uptimeTolerance is how much the uptime of the same machine may differ.
const uptimeTolerance = 10 * time.Second

// ownMachine returns the position of the server that MagiRack runs on, or -1.
// Containers share the uptime of their server, virtual machines do not. Several
// servers may have started at the same moment, for example after a power cut, so
// a server that is known to run this program wins.
func ownMachine(states []hostState, uptime time.Duration) int {
	position, closest, proven := -1, uptimeTolerance+1, false
	for index, state := range states {
		proof := slices.ContainsFunc(state.Guests, func(guest Guest) bool { return guest.Self }) ||
			slices.ContainsFunc(state.addresses, isOwn)
		if proven && !proof {
			continue
		}
		if proof && !proven {
			position, closest, proven = -1, uptimeTolerance+1, true
		}
		expected := time.Duration(state.Uptime)*time.Second + time.Since(state.readAt)
		if difference := (uptime - expected).Abs(); state.Problem == nil && difference < closest {
			position, closest = index, difference
		}
	}
	return position
}

func (s *Service) addSensors(states []hostState) {
	uptime, err := sensors.Uptime()
	if err != nil {
		return
	}
	position := ownMachine(states, uptime)
	if position < 0 {
		return
	}
	host := &states[position].Host
	reading := s.sensors.Read()
	host.Model = s.sensors.Model()
	host.CPUTemperatures = reading.Processors
	host.FanSpeeds = reading.Fans
	host.Power = reading.Power
	for index := range host.Disks {
		if temperature, ok := reading.Disks[strings.TrimPrefix(host.Disks[index].ID, "/dev/")]; ok {
			host.Disks[index].Temperature = &temperature
		}
	}
}

// isOwn tells whether an address belongs to this computer.
func isOwn(address string) bool {
	parsed, err := netip.ParseAddr(address)
	if err != nil {
		return false
	}
	own, _ := net.InterfaceAddrs()
	return slices.ContainsFunc(own, func(entry net.Addr) bool {
		prefix, err := netip.ParsePrefix(entry.String())
		return err == nil && prefix.Addr() == parsed
	})
}
