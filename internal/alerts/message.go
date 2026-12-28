package alerts

import (
	"fmt"
	"strings"
	"time"

	"github.com/Mati-l33t/magirack/internal/monitor"
	"github.com/Mati-l33t/magirack/internal/store"
)

// Event is the reason for a message.
type Event string

const (
	EventAlert  Event = "alert"
	EventSolved Event = "solved"
	EventUpdate Event = "update"
	EventTest   Event = "test"
)

const (
	// levelOK is the level of messages that need no action.
	levelOK     = "ok"
	levelFailed = string(monitor.HealthFailed)

	// Services refuse messages that are much longer than these.
	longestTitle = 200
	longestText  = 3000
)

// Message is what the owner gets to read. Each service shows it in its own way.
type Message struct {
	Event  Event
	Alerts []store.Alert
	// Updates are only there with EventUpdate.
	Updates []monitor.AppUpdate
	At      time.Time

	zone *time.Location
	// link is the address of the app, or empty.
	link string
}

// only leaves out updates, and alerts that never got serious.
func (m Message) only(serious bool) Message {
	if !serious || m.Event == EventTest {
		return m
	}
	var kept []store.Alert
	for _, alert := range m.Alerts {
		if alert.Level == levelFailed {
			kept = append(kept, alert)
		}
	}
	m.Alerts, m.Updates = kept, nil
	return m
}

func (m Message) empty() bool {
	return m.Event != EventTest && len(m.Alerts) == 0 && len(m.Updates) == 0
}

// level is the most serious one of all alerts.
func (m Message) level() string {
	if m.Event != EventAlert {
		return levelOK
	}
	for _, alert := range m.Alerts {
		if alert.Level == levelFailed {
			return alert.Level
		}
	}
	return string(monitor.HealthWarning)
}

// color goes with the level, as in 0xff0000 for red.
func (m Message) color() int {
	switch m.level() {
	case levelFailed:
		return 0xe5484d
	case levelOK:
		return 0x35c27e
	default:
		return 0xffb020
	}
}

func clip(text string, longest int) string {
	if letters := []rune(text); len(letters) > longest {
		return string(letters[:longest-1]) + "…"
	}
	return text
}

func headline(alert store.Alert) string {
	if alert.Device == "" {
		return alert.Title
	}
	return alert.Device + ": " + alert.Title
}

func (m Message) title() string {
	return clip(m.fullTitle(), longestTitle)
}

func (m Message) fullTitle() string {
	switch {
	case m.Event == EventTest:
		return "MagiRack can reach you"
	case m.Event == EventUpdate && len(m.Updates) == 1:
		update := m.Updates[0]
		if update.To == "" {
			return update.App + " has a newer version"
		}
		return update.App + " " + update.To + " is available"
	case m.Event == EventUpdate:
		return fmt.Sprintf("%d apps have a newer version", len(m.Updates))
	case m.Event == EventSolved && len(m.Alerts) == 1:
		return "Solved: " + headline(m.Alerts[0])
	case m.Event == EventSolved:
		return fmt.Sprintf("%d alerts are solved", len(m.Alerts))
	case len(m.Alerts) == 1:
		return headline(m.Alerts[0])
	default:
		return fmt.Sprintf("%d new alerts", len(m.Alerts))
	}
}

func (m Message) text() string {
	return clip(m.fullText(), longestText)
}

func (m Message) fullText() string {
	switch {
	case m.Event == EventTest:
		return "Alerts from your rack will arrive here."
	case m.Event == EventUpdate:
		return m.versions()
	case len(m.Alerts) == 1:
		detail := m.detail(m.Alerts[0])
		return strings.ToUpper(detail[:1]) + detail[1:] + "."
	}
	lines := make([]string, len(m.Alerts))
	for index, alert := range m.Alerts {
		lines[index] = "• " + headline(alert) + ", " + m.detail(alert)
	}
	return strings.Join(lines, "\n")
}

// versions tells what is in use now, and what is new when there are several apps.
func (m Message) versions() string {
	if len(m.Updates) == 1 {
		if from := m.Updates[0].From; from != "" {
			return "You use version " + from + "."
		}
		return "You use an older one."
	}
	lines := make([]string, len(m.Updates))
	for index, update := range m.Updates {
		lines[index] = "• " + update.App
		switch {
		case update.From != "" && update.To != "":
			lines[index] += ": " + update.From + " → " + update.To
		case update.To != "":
			lines[index] += ": " + update.To
		}
	}
	return strings.Join(lines, "\n")
}

// detail tells since when an alert is there, or how long it was.
func (m Message) detail(alert store.Alert) string {
	started := time.Unix(alert.StartedAt, 0)
	if m.Event == EventSolved && alert.EndedAt != nil {
		return "it took " + spell(time.Unix(*alert.EndedAt, 0).Sub(started))
	}
	format := "15:04"
	if m.At.Sub(started) > 12*time.Hour {
		format = "2 January, 15:04"
	}
	return "since " + started.In(m.zone).Format(format)
}

func spell(length time.Duration) string {
	minutes := int(length.Minutes())
	switch {
	case minutes < 1:
		return "less than a minute"
	case minutes < 60:
		return fmt.Sprintf("%d min", minutes)
	case minutes < 48*60:
		return fmt.Sprintf("%d h %d min", minutes/60, minutes%60)
	default:
		return fmt.Sprintf("%d days", minutes/60/24)
	}
}

// address leads to the matching page of the app, or is empty.
func (m Message) address() string {
	switch {
	case m.link == "":
		return ""
	case len(m.Alerts) == 1:
		return m.linkTo(m.Alerts[0].Page)
	case len(m.Updates) == 1:
		return m.linkTo(m.Updates[0].Page)
	case len(m.Updates) > 1:
		return m.linkTo("/storage")
	default:
		return m.linkTo("/alerts")
	}
}

func (m Message) linkTo(page string) string {
	if m.link == "" {
		return ""
	}
	return strings.TrimRight(m.link, "/") + "/#" + page
}
