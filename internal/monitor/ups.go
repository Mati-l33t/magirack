package monitor

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Mati-l33t/magirack/internal/bounds"
	"github.com/Mati-l33t/magirack/internal/nut"
)

const (
	upsInterval = 3 * time.Second
	loadWarning = 0.9
	pageUPS     = "/ups"

	// ViaNUT and viaFirewall tell where a UPS is known from.
	ViaNUT      = "NUT"
	viaFirewall = "pfSense"

	titleUPSGone   = "The UPS does not answer"
	titleUPSSilent = "pfSense no longer tells about the UPS"
)

// UPS is a battery backup.
type UPS struct {
	Name  string `json:"name"`
	Model string `json:"model"`
	// Via is what tells about it: "NUT" or "pfSense".
	Via string `json:"via"`
	// Problem is set while nothing is known. The other values are then old.
	Problem *Problem `json:"problem"`
	Health  Health   `json:"health"`
	// Status puts the state in a few words.
	Status string `json:"status"`
	// OnBattery is true while the mains are gone, and Since is when that began.
	OnBattery bool     `json:"onBattery"`
	Since     *float64 `json:"since"`
	// Charge and Load are from 0 to 1. All values are nil when the UPS does not have them.
	Charge *float64 `json:"charge"`
	Load   *float64 `json:"load"`
	// Runtime is how many seconds the UPS expects its battery to last.
	Runtime *float64 `json:"runtime"`
	// Power is what the devices take, in watts, and Voltage is that of the mains.
	Power       *float64 `json:"power"`
	Voltage     *float64 `json:"voltage"`
	Temperature *float64 `json:"temperature"`

	low, worn, overloaded, unprotected bool
}

type upsWatcher struct {
	follower[UPS]
}

func newUPSWatcher(log *slog.Logger) *upsWatcher {
	return &upsWatcher{follower[UPS]{
		name: "the UPS", log: log, describe: describeUPS,
		problem: func(ups *UPS) **Problem { return &ups.Problem },
	}}
}

// connect replaces the UPS. Without a connection it only disconnects.
func (w *upsWatcher) connect(connection *nut.Connection) {
	if connection == nil {
		w.disconnect()
		return
	}
	w.follow(&UPS{Name: connection.Name, Via: ViaNUT, Health: HealthUnknown}, func(ctx context.Context) error { return w.watch(ctx, *connection) })
}

func describeUPS(err error) string {
	if errors.Is(err, nut.ErrDriver) || errors.Is(err, nut.ErrNone) {
		return titleUPSGone
	}
	return "The server of the UPS does not respond"
}

func (w *upsWatcher) watch(ctx context.Context, connection nut.Connection) error {
	session, err := nut.Open(ctx, connection)
	if err != nil {
		return err
	}
	defer session.Close()
	ticker := time.NewTicker(upsInterval)
	defer ticker.Stop()
	for {
		reading, err := session.Read(connection.Name)
		if err != nil {
			return err
		}
		ups := readUPS(reading)
		if ups == nil {
			return nut.ErrDriver
		}
		ups.Via = ViaNUT
		w.receive(ups.after(w.current()))
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

// after keeps the time since when the UPS runs on battery.
func (u *UPS) after(last *UPS) *UPS {
	if u.OnBattery {
		u.Since = new(now())
		if last != nil && last.OnBattery {
			u.Since = last.Since
		}
	}
	return u
}

// readUPS returns nil when the UPS does not answer.
func readUPS(from nut.UPS) *UPS {
	flags := strings.Fields(from.Values["ups.status"])
	if len(flags) == 0 {
		return nil
	}
	has := func(flag string) bool { return slices.Contains(flags, flag) }
	first := func(names ...string) string {
		for _, name := range names {
			if value := from.Values[name]; value != "" {
				return value
			}
		}
		return ""
	}
	number := func(name string, divisor float64) *float64 {
		value, err := strconv.ParseFloat(from.Values[name], 64)
		// Some drivers write "nan" for values they cannot read. JSON has no such numbers.
		if err != nil || !bounds.Sane(value) {
			return nil
		}
		return new(value / divisor)
	}

	ups := &UPS{
		Name: from.Name, Model: first("ups.model", "device.model"), Health: HealthOK, Status: "On mains power",
		Charge: number("battery.charge", 100), Load: number("ups.load", 100), Runtime: number("battery.runtime", 1),
		Power: number("ups.realpower", 1), Voltage: number("input.voltage", 1), Temperature: number("ups.temperature", 1),
	}
	if maker := first("ups.mfr", "device.mfr"); !strings.HasPrefix(strings.ToLower(ups.Model), strings.ToLower(maker)) {
		ups.Model = strings.TrimSpace(maker + " " + ups.Model)
	}
	if most := number("ups.realpower.nominal", 1); ups.Power == nil && most != nil && ups.Load != nil {
		ups.Power = new(*ups.Load * *most)
	}

	// A test of the battery looks the same as a power cut.
	testing := has("CAL") || strings.Contains(strings.ToLower(from.Values["ups.test.result"]), "in progress")
	ups.OnBattery = has("OB") && !testing
	ups.low = has("FSD") || ups.OnBattery && has("LB")
	ups.worn, ups.overloaded, ups.unprotected = has("RB"), has("OVER"), has("OFF") || has("BYPASS")
	state := func(health Health, status string) { ups.Health, ups.Status = health, status }
	switch {
	case ups.low:
		state(HealthFailed, "Battery almost empty")
	case ups.OnBattery:
		state(HealthFailed, "On battery")
	case ups.overloaded:
		state(HealthFailed, "Overloaded")
	case has("OFF"):
		state(HealthWarning, "Turned off")
	case has("BYPASS"):
		state(HealthWarning, "No protection")
	case ups.worn:
		state(HealthWarning, "Needs a new battery")
	case testing:
		ups.Status = "Testing the battery"
	case ups.Charge != nil && *ups.Charge < 1 && !has("DISCHRG"):
		ups.Status = "Charging"
	}
	return ups
}

// followFirewall returns the UPS after a new state of the firewall. The list
// is nil when nothing could be read.
func (u *UPS) followFirewall(list []nut.UPS) *UPS {
	if list != nil && len(list) == 0 {
		return nil
	}
	if len(list) > 0 {
		if next := readUPS(list[0]); next != nil {
			next.Via = viaFirewall
			return next.after(u)
		}
		if u == nil {
			u = &UPS{Name: list[0].Name, Via: viaFirewall, Health: HealthUnknown}
		}
	}
	if u == nil || u.Problem != nil {
		return u
	}
	gone := *u
	gone.Problem = &Problem{Title: titleUPSGone, Since: now()}
	return &gone
}

// upsAttention lists what the owner should look at on the UPS.
func upsAttention(ups *UPS, firewall *Firewall, f *finder) {
	if ups == nil {
		return
	}
	if ups.Problem != nil {
		// The silence of the firewall is mentioned already. After its start the UPS takes a while to answer.
		started := firewall != nil && firewall.Problem == nil && firewall.Uptime > startingTime.Seconds()
		if ups.Via == ViaNUT || ups.Problem.Title == titleUPSGone && started {
			f.add("ups", HealthWarning, "", "%s", ups.Problem.Title)
		}
		return
	}
	if ups.OnBattery {
		f.add("ups-battery", HealthFailed, "", "The power is out, the UPS runs on battery")
	}
	if ups.low {
		f.add("ups-low", HealthFailed, "", "The battery of the UPS is almost empty")
	}
	if ups.worn {
		f.add("ups-worn", HealthWarning, "", "The UPS asks for a new battery")
	}
	if ups.unprotected {
		f.add("ups-off", HealthWarning, "", "The UPS does not protect anything (%s)", strings.ToLower(ups.Status))
	}
	switch {
	case ups.overloaded:
		f.add("ups-load", HealthFailed, "", "The UPS is overloaded")
	case ups.Load != nil:
		if level, load := f.fill("ups-load", *ups.Load, 1, loadWarning, 1); level != HealthOK {
			f.add("ups-load", level, "", "The UPS carries %.0f%% of what it can", load*100).Value = load
		}
	}
}
