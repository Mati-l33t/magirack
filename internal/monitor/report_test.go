package monitor

import (
	"io"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/Mati-l33t/magirack/internal/pfsense"
)

func gateway(name string, delay, loss float64) pfsense.Gateway {
	return pfsense.Gateway{
		Name: name + "_DHCP", Interface: name, Watched: true, Default: name == "WAN", Delay: &delay, Loss: &loss,
		DelayLimits: [2]float64{200, 500}, LossLimits: [2]float64{10, 20},
	}
}

func titles(firewall *Firewall, raised map[string]bool) []string {
	list := []string{}
	for _, item := range attention(Sample{Firewall: firewall}, nil, DefaultRules, raised) {
		list = append(list, string(item.Level)+": "+item.Title)
	}
	return list
}

func TestReportAttention(t *testing.T) {
	heat := []struct {
		Sensor string  `json:"sensor"`
		Value  float64 `json:"value"`
	}{{"dev.cpu.0.temperature", 60}, {"dev.cpu.1.temperature", 86}}
	tests := map[string]struct {
		state pfsense.State
		want  []string
	}{
		"fine": {pfsense.State{
			Gateways:   []pfsense.Gateway{gateway("WAN", 9, 0), {Name: "OFF", Watched: false}, {Name: "NEW", Watched: true}},
			DynamicDNS: []pfsense.DynamicName{{Host: "a", Enabled: true, Address: "8.8.8.8", Current: "8.8.8.8"}, {Host: "b", Address: "old", Current: "8.8.8.8"}, {Host: "c", Enabled: true, Address: "8.8.8.8"}},
			Services:   []pfsense.Service{{Name: "unbound", Enabled: true, Running: true}, {Name: "x"}},
			Tunnels:    []pfsense.Tunnel{{Name: "Phones", Serves: true}, {Name: "Office", Peers: []pfsense.Peer{{Connected: true}}}},
		}, []string{}},
		"line": {pfsense.State{Gateways: []pfsense.Gateway{gateway("WAN", 9, 100), gateway("VPN", 9, 24), gateway("LTE", 9, 12), gateway("DSL", 640, 0), gateway("SAT", 210, 0)}}, []string{
			"failed: The connection WAN is down", "failed: The connection VPN loses 24% of its packets", "failed: The connection DSL is slow (640 ms)",
			"warning: The connection LTE loses 12% of its packets", "warning: The connection SAT is slow (210 ms)",
		}},
		"names": {pfsense.State{DynamicDNS: []pfsense.DynamicName{{Host: "a", Enabled: true, Address: "8.8.4.4", Current: "8.8.8.8"}, {Host: "b", Enabled: true, Current: "8.8.8.8"}}}, []string{
			"warning: a points to an old address", "warning: The dynamic DNS name b was never updated",
		}},
		"services": {pfsense.State{
			Services: []pfsense.Service{{Name: "openvpn", Description: "OpenVPN client: Office", Enabled: true}, {Name: "ntpd", Description: "NTP clock sync", Enabled: true}},
			Tunnels:  []pfsense.Tunnel{{Name: "Office"}, {Name: "Home"}},
		}, []string{"failed: Service stopped: OpenVPN client: Office and NTP clock sync", "warning: VPN not connected: Home"}},
		"heat":   {pfsense.State{Temperatures: heat}, []string{"warning: pfSense is at 86 °C"}},
		"notice": {pfsense.State{Notices: []pfsense.Notice{{Text: "old"}, {Text: "The rules could not be loaded"}}}, []string{"warning: pfSense says: The rules could not be loaded"}},
	}
	for name, test := range tests {
		var known reports
		known.arrived(&test.state)
		if got := titles(known.complete(&Firewall{Uptime: 7200, StatesLimit: 1}), nil); !slices.Equal(got, test.want) {
			t.Errorf("%s:\n got %q\nwant %q", name, got, test.want)
		}
	}
}

func TestReportsStop(t *testing.T) {
	var known reports
	firewall := &Firewall{StatesLimit: 1}
	if known.reset(false); known.complete(firewall) != firewall {
		t.Error("there are details without a program")
	}
	known.reset(true)
	if got := titles(known.complete(firewall), nil); len(got) > 0 {
		t.Errorf("right after the start: %q", got)
	}
	want := []string{"warning: pfSense no longer sends its logs"}
	known.started = time.Now().Add(-time.Hour)
	if got := titles(known.complete(firewall), nil); !slices.Equal(got, want) {
		t.Errorf("without a report: %q", got)
	}
	known.arrived(&pfsense.State{Gateways: []pfsense.Gateway{gateway("WAN", 9, 100)}})
	known.at = time.Now().Add(-time.Hour)
	if got := titles(known.complete(firewall), nil); !slices.Equal(got, want) {
		t.Errorf("after the last report: %q", got)
	}
	known.arrived(nil)
	if details := known.complete(firewall).Details; details.Silent || details.Gateways[0].Status != "Does not answer" {
		t.Errorf("a report without a state changed the details: %+v", details)
	}
}

func TestReportNames(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	service := &Service{nas: newNASWatcher("NAS", SourceNAS, nil, nil, log), firewall: newFirewallWatcher(log)}
	service.firewall.latest = &Firewall{
		Networks: []FirewallNetwork{{Name: "WAN", Device: "em1", Addresses: []string{"203.0.113.4"}}},
		devices:  []pfsense.Device{{Address: "192.0.2.40", Hardware: "02:00:5e:00:00:40"}, {Address: "192.0.2.41", Hardware: "02:00:5e:00:00:41"}},
	}
	state := &pfsense.State{Leases: []pfsense.Lease{
		{Address: "192.0.2.40", Hardware: "02:00:5E:00:00:40", Name: "tv", Note: "Living room", Fixed: true},
		// Another device has the address by now.
		{Address: "192.0.2.41", Hardware: "02:00:5e:00:00:99", Name: "old"},
	}}
	service.ReceiveReport(state)
	devices := service.SeenDevices()
	if devices[0].Name != "tv" || devices[0].Note != "Living room" || !devices[0].Fixed || devices[1].Name != "" {
		t.Errorf("devices: %+v", devices)
	}
	names := service.FirewallNames()
	if names.Devices["192.0.2.40"] != "tv" || names.Devices["203.0.113.4"] != "pfSense" || names.Networks["em1"] != "WAN" {
		t.Errorf("names: %+v", names)
	}
}

// What the firewall could not read is neither gone nor solved.
func TestUnreadableReports(t *testing.T) {
	var known reports
	firewall := &Firewall{Uptime: 7200, StatesLimit: 1}
	fresh := func() [2]bool {
		answers := answering(Sample{Firewall: known.complete(firewall)})
		return [2]bool{answers[SourceFirewall], answers[SourceReports]}
	}
	known.reset(true)
	answers := answering(Sample{Firewall: known.complete(firewall)})
	if ups, expected := answers[SourceUPS]; !expected || ups || fresh() != [2]bool{true, false} {
		t.Errorf("before the first report: %v", answers)
	}

	want := []string{"failed: The connection WAN is down", "failed: Service stopped: ntpd"}
	known.arrived(&pfsense.State{Gateways: []pfsense.Gateway{gateway("WAN", 9, 100)}, Services: []pfsense.Service{{Name: "ntpd", Enabled: true}}})
	for _, problems := range [][]string{{}, {"gateways: no such function", "services: x"}, {"state: it took too long"}} {
		if len(problems) > 0 && !known.arrived(&pfsense.State{Problems: problems}) {
			t.Errorf("%q: the state is asked for once more", problems)
		}
		if got := titles(known.complete(firewall), nil); !slices.Equal(got, want) || fresh() != [2]bool{true, true} {
			t.Errorf("%q: %q", problems, got)
		}
	}
	known.arrived(&pfsense.State{Gateways: []pfsense.Gateway{gateway("WAN", 9, 0)}, Problems: []string{"leases: x"}})
	if got := titles(known.complete(firewall), nil); len(got) > 0 {
		t.Errorf("after it was solved: %q", got)
	}
	known.readAt = time.Now().Add(-time.Hour)
	if fresh() != [2]bool{true, false} {
		t.Error("an old state counts as a fresh one")
	}
	if ups, connected := answering(Sample{Firewall: known.complete(firewall)})[SourceUPS]; connected {
		t.Errorf("there is a UPS that nobody told about: %v", ups)
	}
}
