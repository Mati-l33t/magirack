package monitor

import (
	"slices"
	"testing"
	"time"

	"github.com/Mati-l33t/magirack/internal/nut"
	"github.com/Mati-l33t/magirack/internal/pfsense"
)

func reading(status string, values ...string) nut.UPS {
	ups := nut.UPS{Name: "office", Values: map[string]string{"ups.status": status, "ups.mfr": "ACME", "ups.model": "Smart 1500", "battery.charge": "100", "ups.load": "20"}}
	for index := 0; index < len(values); index += 2 {
		ups.Values[values[index]] = values[index+1]
	}
	return ups
}

func upsTitles(ups *UPS, firewall *Firewall) []string {
	list := []string{}
	for _, item := range attention(Sample{UPS: ups, Firewall: firewall}, nil, DefaultRules, nil) {
		if item.Source == SourceUPS {
			list = append(list, string(item.Level)+": "+item.Title)
		}
	}
	return list
}

func TestUPSStates(t *testing.T) {
	tests := map[string]struct {
		from   nut.UPS
		status string
		want   []string
	}{
		"fine":       {reading("OL"), "On mains power", []string{}},
		"charging":   {reading("OL CHRG", "battery.charge", "64"), "Charging", []string{}},
		"battery":    {reading("OB DISCHRG"), "On battery", []string{"failed: The power is out, the UPS runs on battery"}},
		"low":        {reading("OB LB"), "Battery almost empty", []string{"failed: The power is out, the UPS runs on battery", "failed: The battery of the UPS is almost empty"}},
		"worn":       {reading("OL RB"), "Needs a new battery", []string{"warning: The UPS asks for a new battery"}},
		"test":       {reading("OB DISCHRG", "ups.test.result", "In progress"), "Testing the battery", []string{}},
		"overloaded": {reading("OL OVER", "ups.load", "112"), "Overloaded", []string{"failed: The UPS is overloaded"}},
		"loaded":     {reading("OL", "ups.load", "93"), "On mains power", []string{"warning: The UPS carries 93% of what it can"}},
		"bypass":     {reading("OL BYPASS"), "No protection", []string{"warning: The UPS does not protect anything (no protection)"}},
	}
	for name, test := range tests {
		ups := readUPS(test.from)
		if ups.Status != test.status {
			t.Errorf("%s: the status is %q", name, ups.Status)
		}
		if got := upsTitles(ups, nil); !slices.Equal(got, test.want) {
			t.Errorf("%s:\n got %q\nwant %q", name, got, test.want)
		}
	}
	ups := readUPS(reading("OL", "ups.realpower.nominal", "900", "input.voltage", "231.4", "battery.runtime", "x", "ups.temperature", "nan", "battery.charge", "inf"))
	if ups.Temperature != nil || ups.Charge != nil {
		t.Errorf("numbers that JSON does not have: %+v", ups)
	}
	ups = readUPS(reading("OL", "ups.realpower.nominal", "900", "input.voltage", "231.4", "battery.runtime", "x"))
	if ups.Model != "ACME Smart 1500" || *ups.Charge != 1 || *ups.Power != 180 || *ups.Voltage != 231.4 || ups.Runtime != nil {
		t.Errorf("values: %+v", ups)
	}
}

func TestUPSOfFirewall(t *testing.T) {
	var known reports
	firewall := &Firewall{Uptime: 7200, StatesLimit: 1}
	battery := func() *UPS { return known.battery(known.complete(firewall)) }
	arrived := func(list []nut.UPS) { known.arrived(&pfsense.State{UPS: list}) }
	if known.reset(true); battery() != nil {
		t.Error("there is a UPS before the first report")
	}
	arrived([]nut.UPS{reading("OB")})
	since := *battery().Since
	time.Sleep(3 * time.Millisecond)
	arrived([]nut.UPS{reading("OB", "battery.charge", "70")})
	if ups := battery(); *ups.Since != since || *ups.Charge != 0.7 || ups.Via != viaFirewall {
		t.Errorf("later on battery: %+v", ups)
	}
	// The last values stay when nothing can be read any more.
	arrived(nil)
	want := []string{"warning: The UPS does not answer"}
	if ups := battery(); *ups.Charge != 0.7 || !slices.Equal(upsTitles(ups, firewall), want) {
		t.Errorf("without NUT: %+v, %q", ups, upsTitles(ups, firewall))
	}
	arrived([]nut.UPS{{Name: "office"}})
	if ups := battery(); ups.Problem == nil || len(upsTitles(ups, &Firewall{Uptime: 60})) > 0 {
		t.Errorf("right after a start: %+v", ups)
	}
	arrived([]nut.UPS{reading("OL")})
	if ups := battery(); ups.Problem != nil || ups.Since != nil {
		t.Errorf("back again: %+v", ups)
	}
	known.at = time.Now().Add(-time.Hour)
	if ups := battery(); ups.Problem == nil || len(upsTitles(ups, firewall)) > 0 {
		t.Errorf("a silent firewall: %+v", ups)
	}
	if arrived([]nut.UPS{}); battery() != nil {
		t.Error("the UPS is still there after it was removed")
	}
}

func TestStartWithoutShutdown(t *testing.T) {
	state := pfsense.State{}
	state.Start.Unclean = true
	for uptime, want := range map[float64]int{0: 0, 600: 1, 90000: 0} {
		var known reports
		known.arrived(&state)
		if got := titles(known.complete(&Firewall{Uptime: uptime, StatesLimit: 1}), nil); len(got) != want {
			t.Errorf("after %.0f seconds: %q", uptime, got)
		}
	}
}
