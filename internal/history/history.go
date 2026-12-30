// Package history records how the devices are doing over time.
//
// It keeps averages of the most important values for charts, and the whole
// state of the rack as moments that the browser can go back to. Both get less
// detailed with age, so the history stays small.
package history

import (
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Mati-l33t/magirack/internal/monitor"
	"github.com/Mati-l33t/magirack/internal/store"
)

const (
	minute = 60
	hour   = 60 * minute
	day    = 24 * hour

	// The steps of the recorded averages.
	fine   = minute
	middle = 10 * minute
	coarse = 2 * hour

	// waitingRecords is how many minutes may wait for a slow disk.
	waitingRecords = 5
)

// keepValues tells for each step how long its averages stay.
var keepValues = map[int64]int64{fine: 2 * day, middle: 40 * day, coarse: 2 * 366 * day}

// The ranks of moments and how long each of them stays.
const (
	everyMinute = iota
	everyTenMinutes
	everyHour
)

var keepMoments = []int64{everyMinute: 2 * day, everyTenMinutes: 9 * day, everyHour: 40 * day}

var ErrUnknownRange = errors.New("unknown time range")

// ranges are the periods that charts can show.
var ranges = map[string]struct{ length, step, period int64 }{
	"hour":  {hour, fine, fine},
	"day":   {day, fine, 5 * minute},
	"week":  {7 * day, middle, 30 * minute},
	"month": {30 * day, middle, 2 * hour},
	"year":  {365 * day, coarse, day},
}

// Recorder writes the history. It is an observer of the monitor.
type Recorder struct {
	store   *store.Store
	log     *slog.Logger
	records chan record
	done    chan struct{}

	// The current minute. Only Observe uses it.
	minute int64
	sums   map[string]sum
	latest monitor.Sample

	// base is the last moment that stands alone. Only write uses it.
	base     store.Moment
	baseText []byte
}

type sum struct {
	total float64
	count float64
}

type record struct {
	minute int64
	values map[string]float64
	sample monitor.Sample
}

func NewRecorder(database *store.Store, log *slog.Logger) *Recorder {
	recorder := &Recorder{store: database, log: log, records: make(chan record, waitingRecords), done: make(chan struct{}), sums: map[string]sum{}}
	go recorder.write()
	return recorder
}

// Close writes what is left. Observe must not be called any more.
func (r *Recorder) Close() {
	r.finishMinute()
	close(r.records)
	<-r.done
}

// Observe adds a sample to the current minute.
func (r *Recorder) Observe(sample *monitor.Sample) {
	if current := int64(sample.Time) / minute * minute; current != r.minute {
		r.finishMinute()
		r.minute = current
	}
	for name, value := range measure(*sample) {
		known := r.sums[name]
		r.sums[name] = sum{known.total + value, known.count + 1}
	}
	r.latest = *sample
}

func (r *Recorder) finishMinute() {
	if r.latest.Time == 0 {
		return
	}
	values := map[string]float64{}
	for name, sum := range r.sums {
		values[name] = sum.total / sum.count
	}
	select {
	case r.records <- record{r.minute, values, r.latest}:
	default:
		r.log.Warn("the disk is too slow for the history")
	}
	r.sums, r.latest = map[string]sum{}, monitor.Sample{}
}

// measure returns the values that charts show, by device and name.
func measure(sample monitor.Sample) map[string]float64 {
	values := map[string]float64{}
	note := func(device, name string, value *float64) {
		if value != nil && sample.Answering[device] {
			values[device+"/"+name] = *value
		}
	}
	for _, host := range sample.Hosts {
		note(host.ID, "power", host.Power)
		if len(host.CPUTemperatures) > 0 {
			note(host.ID, "temperature", new(slices.Max(host.CPUTemperatures)))
		}
	}
	for _, server := range slices.Concat(sample.NAS, sample.Dockers) {
		device := server.Source()
		note(device, "cpu", server.CPU)
		note(device, "memory", &server.MemoryUsed)
		note(device, "temperature", server.Temperature)
		note(device, "used", &server.Used)
		note(device, "received", server.Received)
		note(device, "sent", server.Sent)
	}
	if firewall := sample.Firewall; firewall != nil {
		note(monitor.SourceFirewall, "cpu", firewall.CPU)
		note(monitor.SourceFirewall, "download", firewall.Download)
		note(monitor.SourceFirewall, "upload", firewall.Upload)
		note(monitor.SourceFirewall, "blocked", firewall.BlockedPerMinute)
		note(monitor.SourceFirewall, "states", &firewall.States)
		if details := firewall.Details; details != nil && !details.Silent {
			note(monitor.SourceFirewall, "temperature", details.Temperature)
			// The way to the internet is the first one.
			if len(details.Gateways) > 0 {
				note(monitor.SourceFirewall, "delay", details.Gateways[0].Delay)
				note(monitor.SourceFirewall, "loss", details.Gateways[0].Loss)
			}
		}
	}
	if ups := sample.UPS; ups != nil {
		note(monitor.SourceUPS, "charge", ups.Charge)
		note(monitor.SourceUPS, "load", ups.Load)
		note(monitor.SourceUPS, "power", ups.Power)
		note(monitor.SourceUPS, "voltage", ups.Voltage)
	}
	for _, website := range sample.Websites {
		// It is the share of the time in which the website worked.
		switch series := monitor.SourceWebsite + strconv.Itoa(website.ID) + "/up"; {
		case website.Problem != nil:
			values[series] = 0
		case website.Delay != nil:
			values[series] = 1
		}
	}
	return values
}

// write saves one minute after the other.
func (r *Recorder) write() {
	defer close(r.done)
	// Whatever happened before the last stop may not have been averaged yet. The
	// oldest period is left alone: some of its minutes can already be gone, and
	// what is left would replace the right average.
	oldest := time.Now().Unix() - keepValues[fine]
	r.report("averaging the history", r.rollUp((oldest/middle+1)*middle))
	var cleaned int64
	for next := range r.records {
		r.report("saving values", r.store.SaveValues(fine, next.minute, next.values))
		r.report("saving a moment", r.saveMoment(next.minute, next.sample))
		if (next.minute+fine)%middle == 0 {
			r.report("averaging the history", r.rollUp(next.minute))
		}
		if next.minute-cleaned >= hour {
			cleaned = next.minute
			r.report("cleaning the history", r.clean(next.minute))
		}
	}
}

func (r *Recorder) report(action string, err error) {
	if err != nil {
		r.log.Error(action, "error", err)
	}
}

func (r *Recorder) rollUp(since int64) error {
	return errors.Join(r.store.RollUp(fine, middle, since), r.store.RollUp(middle, coarse, since))
}

func (r *Recorder) clean(now int64) error {
	var problems []error
	for step, age := range keepValues {
		problems = append(problems, r.store.DeleteValues(step, now-age))
	}
	for rank, age := range keepMoments {
		problems = append(problems, r.store.DeleteMoments(rank, now-age))
	}
	return errors.Join(problems...)
}

// Point has a "time" and the values that were known then. "recorded" is for how
// many seconds of the period there are values, because the first and the last
// period are rarely complete, and neither is one with a restart.
type Point map[string]float64

// names are the values of each kind of device.
var names = map[string][]string{
	"host":                 {"temperature", "power"},
	monitor.SourceNAS:      {"cpu", "memory", "temperature", "used", "received", "sent"},
	monitor.SourceFirewall: {"cpu", "download", "upload", "blocked", "states", "temperature", "delay", "loss"},
	monitor.SourceUPS:      {"charge", "load", "power", "voltage"},
	monitor.SourceWebsite:  {"up"},
}

// Course reads how the values of a server or another device went.
func (r *Recorder) Course(device, length string) ([]Point, error) {
	period, found := ranges[length]
	if !found {
		return nil, ErrUnknownRange
	}
	known := names[device]
	if strings.HasPrefix(device, monitor.SourceNAS+"/") || strings.HasPrefix(device, monitor.SourceDocker) {
		known = names[monitor.SourceNAS]
	}
	if strings.HasPrefix(device, monitor.SourceWebsite) {
		known = names[monitor.SourceWebsite]
	}
	if known == nil {
		known = names["host"]
	}
	var series []string
	for _, name := range known {
		series = append(series, device+"/"+name)
	}
	values, err := r.store.Values(series, period.step, period.period, time.Now().Unix()-period.length)
	if err != nil {
		return nil, err
	}
	points := []Point{}
	for _, value := range values {
		at := float64(value.Time)
		if len(points) == 0 || points[len(points)-1]["time"] != at {
			points = append(points, Point{"time": at})
		}
		point := points[len(points)-1]
		point[strings.TrimPrefix(value.Series, device+"/")] = value.Value
		point["recorded"] = max(point["recorded"], float64(value.Count*period.step))
	}
	return points, nil
}
