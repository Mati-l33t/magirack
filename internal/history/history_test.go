package history

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/Mati-l33t/magirack/internal/monitor"
	"github.com/Mati-l33t/magirack/internal/store"
)

func open(t *testing.T) *store.Store {
	t.Helper()
	database, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	return database
}

func sampleAt(at int64, power float64) monitor.Sample {
	sample := monitor.Sample{Time: float64(at), Answering: map[string]bool{"1.pve": true}, Attention: []monitor.Attention{{ID: "a", Since: float64(at)}}}
	host := monitor.Host{ID: "1.pve", Name: "pve", Power: &power, CPUTemperatures: []float64{50, 60}, MemoryTotal: 68719476736, Guests: []monitor.Guest{}}
	for id := range 30 {
		host.Guests = append(host.Guests, monitor.Guest{
			Key: fmt.Sprintf("1.%d", 100+id), ID: 100 + id, Name: fmt.Sprintf("guest-%d", id), Kind: "lxc", Running: true,
			CPU: rand.Float64() / 10, MemoryUsed: 1e9 * rand.Float64(), MemoryTotal: 4294967296, Uptime: float64(at - 1e6), Apps: []store.App{}, Tags: []string{},
		})
	}
	sample.Hosts = []monitor.Host{host}
	return sample
}

func TestRecorder(t *testing.T) {
	database := open(t)
	recorder := NewRecorder(database, slog.New(slog.DiscardHandler))
	start := (time.Now().Unix() - 90*minute) / hour * hour
	for number := range int64(90) {
		for second := int64(0); second < minute; second += 20 {
			sample := sampleAt(start+number*minute+second, 100+float64(second))
			recorder.Observe(&sample)
		}
		// Minutes are left out when too many of them wait for the disk.
		for len(recorder.records) > 0 {
			time.Sleep(time.Millisecond)
		}
	}
	recorder.Close()

	points, err := recorder.Course("1.pve", "day")
	if err != nil || len(points) != 18 || points[3]["power"] != 120 || points[3]["temperature"] != 60 {
		t.Errorf("course = %v, %v", points, err)
	}
	if points, _ := recorder.Course("1.pve", "week"); len(points) != 3 || points[0]["power"] != 120 {
		t.Errorf("averages of 10 minutes = %v", points)
	}
	if _, err := recorder.Course("1.pve", "century"); err != ErrUnknownRange {
		t.Errorf("error = %v", err)
	}

	list, err := recorder.Moments(start-10*minute, 10*minute, 11)
	if err != nil {
		t.Fatal(err)
	}
	if string(list[0]) != "null" || string(list[10]) != "null" {
		t.Errorf("times without a recording = %s, %s", list[0], list[10])
	}
	for number, text := range list[1:10] {
		var moment monitor.Sample
		if err := json.Unmarshal(text, &moment); err != nil {
			t.Fatal(err)
		}
		want := start + int64(number+1)*10*minute - 20
		if int64(moment.Time) != want || int64(moment.Attention[0].Since) != want || len(moment.Hosts[0].Guests) != 30 || *moment.Hosts[0].Power != 140 {
			t.Errorf("moment %d = %v", number, moment.Time)
		}
	}
	for _, count := range []int{0, mostMoments + 1} {
		if _, err := recorder.Moments(start, minute, count); err != ErrUnknownRange {
			t.Errorf("%d moments: %v", count, err)
		}
	}

	size, err := database.HistorySize()
	// The oldest average can cover a time from before the start.
	if err != nil || size.Since > start || size.Since <= start-coarse {
		t.Errorf("size = %+v, %v", size, err)
	}
	t.Logf("%d bytes a minute", size.Bytes/90)
}

// The average of a website is the share of the time in which it worked.
func TestWebsites(t *testing.T) {
	recorder := NewRecorder(open(t), slog.New(slog.DiscardHandler))
	start := (time.Now().Unix() - 10*minute) / (5 * minute) * 5 * minute
	for second := range int64(5 * minute) {
		website := monitor.Website{ID: 3, Delay: new(20.0)}
		if second >= 4*minute {
			website.Problem = &monitor.Problem{}
		}
		recorder.Observe(&monitor.Sample{Time: float64(start + second), Websites: []monitor.Website{website, {ID: 4}}})
		for len(recorder.records) > 0 {
			time.Sleep(time.Millisecond)
		}
	}
	recorder.Close()
	points, err := recorder.Course("website/3", "day")
	if err != nil || len(points) != 1 || points[0]["up"] != 0.8 {
		t.Errorf("course = %v, %v", points, err)
	}
	if points, _ := recorder.Course("website/4", "day"); len(points) != 0 {
		t.Errorf("a website that was never checked has %v", points)
	}
}

func TestCleaning(t *testing.T) {
	database := open(t)
	recorder := NewRecorder(database, slog.New(slog.DiscardHandler))
	now := time.Now().Unix() / hour * hour
	recorder.Close()
	old := now - 20*day
	for number := range int64(120) {
		if err := recorder.saveMoment(old+number*minute, sampleAt(old+number*minute, 100)); err != nil {
			t.Fatal(err)
		}
	}
	if err := recorder.clean(now); err != nil {
		t.Fatal(err)
	}
	found, err := database.Moments(old, minute, 120)
	if err != nil || len(found) != 2 || found[0].Time != old || found[60].Time != old+hour {
		t.Errorf("after 20 days %d moments are left, %v", len(found), err)
	}
}
