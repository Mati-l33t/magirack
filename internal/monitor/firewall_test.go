package monitor

import (
	"log/slog"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/Mati-l33t/magirack/internal/pfsense"
	"github.com/Mati-l33t/magirack/internal/store"
)

func TestFirewallRates(t *testing.T) {
	layout := pfsense.Layout{Name: "gateway", Interfaces: []pfsense.Interface{{Name: "WAN", Device: "igb0", Internet: true}, {Name: "LAN", Device: "igb1"}}}
	reading := func(received, blocked float64) pfsense.Reading {
		return pfsense.Reading{
			Blocked:  map[string]float64{"igb0": blocked},
			Traffic:  map[string]pfsense.Traffic{"igb0": {Received: received, Sent: received / 10}, "igb1": {}},
			Networks: map[string]pfsense.Network{"igb0": {Up: true}},
		}
	}
	var rates firewallRates
	start := time.Now()
	first := rates.firewall(start, layout, reading(1000, 100))
	if first.Download != nil || first.BlockedPerMinute != nil {
		t.Error("one reading has no speed")
	}
	// pfSense counts blocked packets only every few seconds, so most steps are zero.
	var last *Firewall
	for step := 1; step <= 60; step++ {
		blocked := 100 + math.Floor(float64(step)/3)*6
		last = rates.firewall(start.Add(time.Duration(step)*2*time.Second), layout, reading(1000+float64(step)*2.5e6, blocked))
	}
	if math.Abs(*last.Download-10) > 0.001 || math.Abs(*last.Upload-1) > 0.001 {
		t.Errorf("download = %v, upload = %v", *last.Download, *last.Upload)
	}
	if math.Abs(*last.BlockedPerMinute-60) > 7 {
		t.Errorf("blocked = %v per minute, want about 60", *last.BlockedPerMinute)
	}
	if len(rates.moments) > 33 {
		t.Errorf("%d old readings are kept", len(rates.moments))
	}
	restarted := rates.firewall(start.Add(122*time.Second), layout, reading(5, 0))
	if restarted.Download != nil || restarted.BlockedPerMinute != nil {
		t.Error("a restart must not look like traffic")
	}
}

func TestFirewallAttention(t *testing.T) {
	online := FirewallNetwork{Name: "WAN", Internet: true, Up: true}
	tests := map[string]*Firewall{
		"":                                    {States: 10, StatesLimit: 100, Networks: []FirewallNetwork{online, {Name: "OPT1"}}},
		"pfSense does not respond":            {Problem: &Problem{Title: "pfSense does not respond"}, Networks: []FirewallNetwork{{Internet: true}}},
		"The internet connection WAN is down": {Networks: []FirewallNetwork{{Name: "WAN", Internet: true}}},
		"pfSense uses 90% of its possible connections": {States: 90, StatesLimit: 100},
		"The disk of pfSense is 91% full":              {DiskUsed: new(91.0), DiskTotal: new(100.0)},
	}
	for want, firewall := range tests {
		got := ""
		for _, item := range attention(Sample{Firewall: firewall}, nil, DefaultRules, nil) {
			got += item.Title
		}
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestSeenDevices(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	service := &Service{nas: []*nasWatcher{newNASWatcher(NASDevice{Kind: store.KindNAS}, nil, nil, log)}, firewall: newFirewallWatcher(log)}
	if got := service.SeenDevices(); got == nil || len(got) != 0 {
		t.Errorf("without a firewall: %v", got)
	}
	service.firewall.latest = &Firewall{devices: []pfsense.Device{
		{Address: "192.0.2.10", Hardware: "02:00:5e:10:00:01", Network: "LAN"}, {Address: "192.0.2.11", Network: "LAN"}, {Address: "192.0.2.12", Network: "LAN"},
	}}
	service.nas[0].latest = &NAS{Name: "nas", address: "192.0.2.11"}
	service.history = []Sample{{Hosts: []Host{{ID: "2.pve", Name: "pve", addresses: []string{"192.0.2.12"}, Guests: []Guest{{ID: 104, Name: "wiki", Address: new("192.0.2.10")}, {ID: 105, Name: "off"}}}}}}
	want := []SeenDevice{
		{Address: "192.0.2.10", Hardware: "02:00:5e:10:00:01", Network: "LAN", Name: "wiki", Page: "/server/2.pve/104"},
		{Address: "192.0.2.11", Network: "LAN", Name: "nas", Page: pageNAS},
		{Address: "192.0.2.12", Network: "LAN", Name: "pve", Page: "/server/2.pve"},
	}
	if got := service.SeenDevices(); !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
