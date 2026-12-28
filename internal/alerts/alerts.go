// Package alerts remembers what needed a look, and sends messages about it.
package alerts

import (
	"cmp"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/Mati-l33t/magirack/internal/monitor"
	"github.com/Mati-l33t/magirack/internal/store"
)

const (
	// noticeable is how long something has to last to be remembered.
	noticeable = 20 * time.Second
	// settled is how long it has to be gone to count as solved.
	settled = time.Minute
	// together is how much earlier an alert may be told in the message of another one.
	together = time.Minute
	// memory is how long alerts are remembered after they ended.
	memory = 366 * 24 * time.Hour
	// longest is how many alerts one request returns.
	longest = 500

	mutesSetting   = "alert-mutes"
	optionsSetting = "alert-options"
	rulesSetting   = "alert-rules"
	newsSetting    = "alert-news"
)

var ErrNoAlert = errors.New("this is not an alert any more")

// Watch follows what needs attention. It is an observer of the monitor.
type Watch struct {
	store  *store.Store
	log    *slog.Logger
	sender *Sender
	now    func() time.Time

	mu      sync.Mutex
	options Options
	rules   monitor.Rules
	open    map[string]*entry
	mutes   map[string]mute
	// held are solved alerts that wait for the end of the quiet hours.
	held    []store.Alert
	cleaned time.Time
	// news are the updates that a message has told about, by the key of the app.
	news map[string]told
	// seen is when the last sample came.
	seen time.Time
}

// entry is an alert that has not ended.
type entry struct {
	store.Alert
	// seen is when it was there last.
	seen time.Time
	// value is the highest one so far. The title belongs to it.
	value    float64
	subjects []string
	// known are the names in the last message, and grown is since when there
	// is another one. It is zero while there is none.
	known []string
	grown time.Time
	// restored is true until it is seen for the first time after a start.
	restored bool
}

// due tells whether a message is needed after the alert has waited for some time.
func (e *entry) due(now time.Time, wait time.Duration) bool {
	if monitor.Health(e.Level).Worse(monitor.Health(e.Told)) {
		return now.Sub(time.Unix(e.StartedAt, 0)) >= wait
	}
	return !e.grown.IsZero() && now.Sub(e.grown) >= wait
}

func (e *entry) told() {
	e.Told, e.known, e.grown = e.Level, e.subjects, time.Time{}
}

type mute struct {
	// Until is zero when the alert is hidden until it is solved.
	Until    int64    `json:"until"`
	Subjects []string `json:"subjects"`
}

// adds tells whether a list has a name that another one does not have.
func adds(list, known []string) bool {
	return slices.ContainsFunc(list, func(name string) bool { return !slices.Contains(known, name) })
}

// NewWatch continues with the alerts that were open when the app stopped.
func NewWatch(database *store.Store, sender *Sender, log *slog.Logger) (*Watch, error) {
	watch := &Watch{
		store: database, log: log, sender: sender, now: time.Now,
		options: DefaultOptions, rules: monitor.DefaultRules, open: map[string]*entry{}, mutes: map[string]mute{},
		news: map[string]told{},
	}
	for key, value := range map[string]any{mutesSetting: &watch.mutes, optionsSetting: &watch.options, rulesSetting: &watch.rules, newsSetting: &watch.news} {
		if _, err := database.Setting(key, value); err != nil {
			return nil, err
		}
	}
	open, err := database.OpenAlerts()
	if err != nil {
		return nil, err
	}
	for _, alert := range open {
		watch.open[alert.Key] = &entry{Alert: alert, seen: watch.now(), restored: true}
	}
	return watch, nil
}

// Observe compares the alerts with a new sample, and notes on what needs
// attention since when it does and whether it is muted.
func (w *Watch) Observe(sample *monitor.Sample) {
	w.mu.Lock()
	defer w.mu.Unlock()
	now := w.now()
	w.seen = now
	w.endMutes(now)

	present := map[string]*entry{}
	for index := range sample.Attention {
		item := &sample.Attention[index]
		known := w.open[item.ID]
		if known == nil {
			known = &entry{Alert: store.Alert{Key: item.ID, StartedAt: now.Unix()}}
			w.open[item.ID] = known
		}
		present[item.ID], known.seen = known, now
		worse := w.update(known, *item, deviceName(*sample, item.Host), now)
		if known.ID == 0 && now.Sub(time.Unix(known.StartedAt, 0)) >= noticeable || known.ID != 0 && worse {
			w.save(known)
		}
		item.Since = float64(known.StartedAt)
		if muted, found := w.mutes[item.ID]; found {
			item.Muted = &monitor.Mute{Until: float64(muted.Until)}
		}
	}

	var solved []store.Alert
	for key, known := range w.open {
		fresh, connected := sample.Answering[known.Source]
		if connected && !fresh {
			// Nobody knows whether it is still there.
			known.seen = now
		}
		if connected && now.Sub(known.seen) < settled {
			continue
		}
		delete(w.open, key)
		hidden, muted := w.mutes[key]
		if muted && hidden.Until == 0 {
			w.endMute(key)
		}
		if known.ID == 0 {
			continue
		}
		known.EndedAt = new(known.seen.Unix())
		w.save(known)
		if connected && !muted && known.Told != "" {
			solved = append(solved, known.Alert)
		}
	}
	w.tell(now, present, solved)
	w.announce(now, sample.AppUpdates())
	if now.Sub(w.cleaned) > time.Hour {
		w.cleaned = now
		if err := w.store.DeleteAlerts(now.Add(-memory).Unix()); err != nil {
			w.log.Error("deleting old alerts", "error", err)
		}
	}
}

// update takes over what is new. It returns true when the alert got more serious.
func (w *Watch) update(known *entry, item monitor.Attention, device string, now time.Time) bool {
	known.Source, known.Device, known.Page = item.Source, device, item.Page
	worse := item.Level.Worse(monitor.Health(known.Level))
	if worse {
		known.Level = string(item.Level)
	}
	if worse || item.Value >= known.value {
		known.Title, known.value = item.Title, item.Value
	}
	known.subjects = item.Subjects
	if known.restored {
		known.known, known.restored = item.Subjects, false
	}
	if !adds(item.Subjects, known.known) {
		known.grown = time.Time{}
	} else if known.grown.IsZero() {
		known.grown = now
	}
	// What was hidden did not include the new name.
	if hidden, found := w.mutes[item.ID]; found && adds(item.Subjects, hidden.Subjects) {
		w.endMute(item.ID)
	}
	return worse
}

func deviceName(sample monitor.Sample, id string) string {
	for _, host := range sample.Hosts {
		if host.ID == id {
			return cmp.Or(host.Sign, host.Name)
		}
	}
	for _, server := range slices.Concat(sample.NAS, sample.Dockers) {
		if server.Source() == id {
			return cmp.Or(server.Sign, server.Name)
		}
	}
	return ""
}

func (w *Watch) save(known *entry) {
	if err := w.store.SaveAlert(&known.Alert); err != nil {
		w.log.Error("saving an alert", "error", err)
	}
}

// tell sends messages about what has lasted long enough, and about what is solved.
func (w *Watch) tell(now time.Time, present map[string]*entry, solved []store.Alert) {
	quiet, wait := w.options.Quiet.includes(now), time.Duration(w.options.Wait)*time.Minute
	due := func(wait time.Duration) (list []*entry) {
		for _, key := range slices.Sorted(maps.Keys(present)) {
			known := present[key]
			_, muted := w.mutes[key]
			waits := quiet && !(w.options.Quiet.Urgent && known.Level == string(monitor.HealthFailed))
			if known.ID != 0 && !muted && !waits && known.due(now, wait) {
				list = append(list, known)
			}
		}
		return list
	}
	var news []store.Alert
	if len(due(wait)) > 0 {
		for _, known := range due(wait - together) {
			known.told()
			w.save(known)
			news = append(news, known.Alert)
		}
	}
	slices.SortStableFunc(news, func(a, b store.Alert) int { return compareLevels(a.Level, b.Level) })
	if len(news) > 0 {
		w.sender.Send(Message{Event: EventAlert, Alerts: news, At: now}, w.options)
	}

	if !w.options.Solved {
		return
	}
	w.held = append(w.held, solved...)
	if len(w.held) > 0 && !quiet {
		w.sender.Send(Message{Event: EventSolved, Alerts: w.held, At: now}, w.options)
		w.held = nil
	}
}

func compareLevels(a, b string) int {
	switch {
	case a == b:
		return 0
	case monitor.Health(a).Worse(monitor.Health(b)):
		return -1
	default:
		return 1
	}
}

// List returns the alerts of a period, the newest first.
func (w *Watch) List(from, to int64) ([]store.Alert, error) {
	return w.store.Alerts(from, to, longest)
}

// Mute hides an alert for some hours, or until it is solved when that is zero.
func (w *Watch) Mute(key string, hours int) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	known := w.open[key]
	if known == nil {
		return ErrNoAlert
	}
	hidden := mute{Subjects: known.subjects}
	if hours > 0 {
		hidden.Until = w.now().Add(time.Duration(hours) * time.Hour).Unix()
	}
	w.mutes[key] = hidden
	return w.saveMutes()
}

// Unmute shows an alert again. The owner knows about it, so there is no message.
func (w *Watch) Unmute(key string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if known := w.open[key]; known != nil && known.ID != 0 {
		known.told()
		w.save(known)
	}
	delete(w.mutes, key)
	return w.saveMutes()
}

// endMutes ends those whose time is over. What is still there then counts as new.
func (w *Watch) endMutes(now time.Time) {
	for key, hidden := range w.mutes {
		if hidden.Until == 0 || now.Unix() < hidden.Until {
			continue
		}
		w.endMute(key)
		if known := w.open[key]; known != nil {
			known.Told = ""
		}
	}
}

func (w *Watch) endMute(key string) {
	delete(w.mutes, key)
	if err := w.saveMutes(); err != nil {
		w.log.Error("saving muted alerts", "error", err)
	}
}

func (w *Watch) saveMutes() error {
	return w.store.SaveSetting(mutesSetting, w.mutes)
}

// Alive returns an error while no samples arrive.
func (w *Watch) Alive() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if silence := w.now().Sub(w.seen); silence > 2*time.Minute {
		return fmt.Errorf("no data for %s", silence.Round(time.Second))
	}
	return nil
}
