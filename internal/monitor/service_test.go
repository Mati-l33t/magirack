package monitor

import (
	"encoding/json"
	"log/slog"
	"testing"
	"time"

	"github.com/Mati-l33t/magirack/internal/nut"
	"github.com/Mati-l33t/magirack/internal/sensors"
	"github.com/Mati-l33t/magirack/internal/store"
)

func TestDevicesWithoutAServer(t *testing.T) {
	// Nothing listens there, so the UPS stays without values.
	ups := &nut.Connection{Host: "127.0.0.1", Port: 1}
	service, err := NewService(Devices{UPS: ups}, nil, sensors.Reader{}, map[store.GuestKey]store.Profile{}, store.Signs{}, nil, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	messages, cancel := service.Subscribe()
	defer cancel()

	wait := func(what string, matches func(message) bool) {
		t.Helper()
		late := time.After(10 * time.Second)
		for {
			select {
			case raw := <-messages:
				var got message
				if err := json.Unmarshal(raw, &got); err != nil {
					t.Fatal(err)
				}
				if matches(got) {
					return
				}
			case <-late:
				t.Fatalf("%s: nothing arrived", what)
			}
		}
	}
	wait("a UPS alone", func(got message) bool {
		if got.Type != "sample" {
			return false
		}
		sample := got.Samples[0]
		return sample.Hosts != nil && len(sample.Hosts) == 0 && sample.UPS != nil && len(sample.NAS) == 0
	})
	service.ConnectUPS(nil)
	wait("nothing is left", func(got message) bool { return got.Type == "problem" && got.Problem.Setup })
}
