package alerts

import (
	"cmp"
	"errors"
	"net/url"
	"time"
	_ "time/tzdata" // Small containers do not have a list of time zones.

	"github.com/Mati-l33t/magirack/internal/monitor"
)

// Options tell when messages are sent.
type Options struct {
	// Wait is how many minutes something has to last before there is a message.
	Wait int `json:"wait"`
	// Solved sends another message at the end.
	Solved bool `json:"solved"`
	// Updates sends a message when an app has a newer version.
	Updates bool  `json:"updates"`
	Quiet   Quiet `json:"quiet"`
	// Link is the address of the app that messages lead to, or empty.
	Link string `json:"link"`
}

// Quiet are hours without messages.
type Quiet struct {
	On bool `json:"on"`
	// From and To are times of the day in minutes.
	From int `json:"from"`
	To   int `json:"to"`
	// Urgent lets serious problems through.
	Urgent bool `json:"urgent"`
	// Zone is the time zone of the owner, as in "Europe/Helsinki".
	Zone string `json:"zone"`
}

// DefaultOptions apply until the owner changes them.
var DefaultOptions = Options{Wait: 2, Solved: true, Updates: true, Quiet: Quiet{From: 23 * 60, To: 7 * 60, Urgent: true}}

const minutesOfDay = 24 * 60

var errOptions = errors.New("these settings are not possible")

func (q Quiet) zone() *time.Location {
	if zone, err := time.LoadLocation(q.Zone); err == nil && q.Zone != "" {
		return zone
	}
	return time.Local
}

// includes tells whether a moment lies within the quiet hours. They can go past midnight.
func (q Quiet) includes(moment time.Time) bool {
	if !q.On {
		return false
	}
	local := moment.In(q.zone())
	minute := local.Hour()*60 + local.Minute()
	if q.From <= q.To {
		return minute >= q.From && minute < q.To
	}
	return minute >= q.From || minute < q.To
}

func (o Options) check() error {
	inDay := func(minute int) bool { return minute >= 0 && minute < minutesOfDay }
	if o.Wait < 0 || o.Wait > 60 || !inDay(o.Quiet.From) || !inDay(o.Quiet.To) {
		return errOptions
	}
	if _, err := time.LoadLocation(o.Quiet.Zone); err != nil {
		return errOptions
	}
	if o.Link != "" {
		if link, err := url.Parse(o.Link); err != nil || link.Host == "" || link.Scheme != "http" && link.Scheme != "https" {
			return errors.New("the address of MagiRack has to start with http:// or https://")
		}
	}
	return nil
}

func checkRules(rules monitor.Rules) error {
	within := func(value, lowest, highest int) bool { return value >= lowest && value <= highest }
	if !within(rules.Processor, 40, 110) || !within(rules.Storage, 50, 99) || !within(rules.GuestDisk, 50, 99) {
		return errOptions
	}
	return nil
}

// Options returns the settings for messages and what counts as a problem.
func (w *Watch) Options() (Options, monitor.Rules) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.options, w.rules
}

// Change saves the settings. The caller passes the rules on to the monitor.
func (w *Watch) Change(options Options, rules monitor.Rules) error {
	if err := cmp.Or(options.check(), checkRules(rules)); err != nil {
		return err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := errors.Join(w.store.SaveSetting(optionsSetting, options), w.store.SaveSetting(rulesSetting, rules)); err != nil {
		return err
	}
	w.options, w.rules = options, rules
	return nil
}
