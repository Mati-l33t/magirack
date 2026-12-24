package monitor

import (
	"testing"
	"time"

	"github.com/Mati-l33t/magirack/internal/netswitch"
)

func TestSwitchRates(t *testing.T) {
	layout := netswitch.Layout{Name: "switch", Ports: []netswitch.Port{{Number: 1, Name: "Desk"}, {Number: 2, Fiber: true}}}
	reading := func(received, sent float64) netswitch.Reading {
		return netswitch.Reading{Ports: map[int]netswitch.State{1: {Up: true, Speed: 1000, Received: &received, Sent: &sent}, 2: {}}}
	}
	var rates switchRates
	start := time.Now()
	if first := rates.state(start, layout, reading(0, 0)); first.Ports[0].Received != nil {
		t.Error("one reading has no speed")
	}
	state := rates.state(start.Add(5*time.Second), layout, reading(625_000, 6_250_000))
	desk, fiber := state.Ports[0], state.Ports[1]
	if *desk.Received != 10 || *desk.Sent != 1 || *desk.Speed != 1000 || *desk.Device != "Desk" {
		t.Errorf("the device receives what the switch sends: %+v", desk)
	}
	if fiber.Speed != nil || fiber.Kind != "fiber" || fiber.Received != nil {
		t.Errorf("port without a link = %+v", fiber)
	}
}

func TestIdentify(t *testing.T) {
	named := "Office"
	state := &Switch{
		neighbours: parseNeighbours("IP address HW type Flags HW address Mask Device\n" +
			"192.0.2.10 0x1 0x2 02:00:00:00:00:10 * eth0\n192.0.2.99 0x1 0x0 00:00:00:00:00:00 * eth0\n"),
		Ports: []SwitchPort{
			{Number: 1, hardware: []string{"020000000001", "020000000010"}},
			{Number: 2, hardware: []string{"020000000020"}},
			{Number: 3, hardware: []string{"020000000030"}, Device: &named},
			{Number: 4, hardware: []string{"020000000040"}},
			{Number: 5, hardware: []string{"020000000050", "020000000051"}},
		},
	}
	firewall := &Firewall{neighbours: map[string]string{"020000000020": "192.0.2.20", "020000000030": "192.0.2.30"}}
	rack := []rackDevice{{id: "server/1.pve", name: "pve", address: "192.0.2.10"}, {id: "nas", name: "nas", address: "192.0.2.30"}, {id: "firewall", name: "gateway"}}
	ports := state.identify(rack, firewall).Ports
	for position, want := range []struct{ device, rack string }{{"pve", "server/1.pve"}, {"192.0.2.20", ""}, {"Office", "nas"}, {"", ""}, {"", ""}} {
		device := ""
		if ports[position].Device != nil {
			device = *ports[position].Device
		}
		if device != want.device || ports[position].Rack != want.rack {
			t.Errorf("port %d = %q %q, want %+v", position+1, device, ports[position].Rack, want)
		}
	}
	if state.Ports[0].Device != nil {
		t.Error("the original must stay as it is")
	}
	if (*Switch)(nil).identify(rack, firewall) != nil {
		t.Error("no switch stays no switch")
	}
}
