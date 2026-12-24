package logbook

import (
	"testing"
	"time"

	"github.com/Mati-l33t/magirack/internal/monitor"
	"github.com/Mati-l33t/magirack/internal/pfsense"
	"github.com/Mati-l33t/magirack/internal/store"
)

func expectCuts(t *testing.T, power *Power, want ...store.PowerCut) {
	t.Helper()
	cuts, err := power.Cuts()
	if err != nil {
		t.Fatal(err)
	}
	if len(cuts) != len(want) {
		t.Fatalf("got %+v", cuts)
	}
	for index, cut := range cuts {
		expected := want[index]
		same := cut.StartedAt == expected.StartedAt && cut.Off == expected.Off && (cut.EndedAt == nil) == (expected.EndedAt == nil)
		if !same || cut.EndedAt != nil && *cut.EndedAt != *expected.EndedAt {
			t.Errorf("cut %d: %+v", index, cut)
		}
	}
}

func TestPowerCutsFromTheLog(t *testing.T) {
	book := newFirewall(t)
	start := time.Now().Add(-time.Hour).Unix()
	receive := func(second int64, text string) {
		t.Helper()
		if _, err := book.Receive(pfsense.Report{Sent: time.Now().UnixMilli(), Log: []pfsense.Line{{Time: (start + second) * 1e6, Program: "upsmon", Text: text}}}); err != nil {
			t.Fatal(err)
		}
	}
	receive(0, "Startup successful")
	receive(10, "UPS office on battery")
	expectCuts(t, book.power, store.PowerCut{StartedAt: start + 10})
	receive(14, "UPS office on line power")
	receive(15, "Communications with UPS office lost")
	receive(100, "UPS office on battery")
	receive(130, "UPS office battery is low")
	receive(400, "Startup successful")
	want := []store.PowerCut{{StartedAt: start + 100, EndedAt: new(start + 400), Off: true}, {StartedAt: start + 10, EndedAt: new(start + 14)}}
	expectCuts(t, book.power, want...)
	// The same line can come from another source a little later.
	receive(399, "UPS office on battery")
	expectCuts(t, book.power, want...)

	lines, err := book.Lines(store.LogQuery{Before: everTime, Level: levelWarning, Limit: 10}, topicPower)
	if err != nil || len(lines) != 5 {
		t.Errorf("warnings about the UPS: %+v, %v", lines, err)
	}
}

func TestPowerCutsFromNUT(t *testing.T) {
	power := newFirewall(t).power
	start := time.Now().Unix()
	observe := func(second int64, onBattery, answers bool) {
		power.Observe(&monitor.Sample{
			Time: float64(start + second), UPS: &monitor.UPS{Via: monitor.ViaNUT, OnBattery: onBattery}, Answering: map[string]bool{monitor.SourceUPS: answers},
		})
	}
	observe(0, false, true)
	observe(10, true, true)
	observe(20, true, true)
	observe(23, false, true)
	short := store.PowerCut{StartedAt: start + 10, EndedAt: new(start + 23)}
	expectCuts(t, power, short)

	observe(100, true, true)
	observe(400, true, false)
	restarted, err := NewPower(power.store, power.log)
	if err != nil {
		t.Fatal(err)
	}
	power = restarted
	observe(500, false, true)
	expectCuts(t, power, store.PowerCut{StartedAt: start + 100, EndedAt: new(start + 500), Off: true}, short)
}
