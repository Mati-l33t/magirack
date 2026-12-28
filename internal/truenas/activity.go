package truenas

import (
	"context"
	"fmt"
	"html"
	"regexp"
	"slices"
	"strings"

	"github.com/Mati-l33t/magirack/internal/nas"
)

const (
	firstActions = 300
	mostActions  = 1000
)

var (
	htmlTags = regexp.MustCompile(`<[^>]*>`)

	alertLevels = map[string]int{
		"INFO": nas.LevelInfo, "NOTICE": nas.LevelNotice, "WARNING": nas.LevelWarning, "ERROR": nas.LevelError, "CRITICAL": 2, "ALERT": 1, "EMERGENCY": 0,
	}
	signIns = map[string]string{
		"API_KEY": "with an API key", "LOGIN_PASSWORD": "with a password", "LOGIN_TWOFACTOR": "with a password and a second factor",
	}
)

// action is an entry of the audit log, in which TrueNAS writes down who did what.
type action struct {
	ID string `json:"audit_id"`
	// Time is in seconds.
	Time    int64  `json:"message_timestamp"`
	User    string `json:"username"`
	Address string `json:"address"`
	Event   string `json:"event"`
	Success bool   `json:"success"`
	Data    struct {
		Method      string `json:"method"`
		Description string `json:"description"`
		Params      []any  `json:"params"`
		Authorized  bool   `json:"authorized"`
		Reason      string `json:"reason"`
		Error       string `json:"error"`
		Credentials struct {
			Kind string `json:"credentials"`
			Data struct {
				User string `json:"username"`
			} `json:"credentials_data"`
		} `json:"credentials"`
	} `json:"event_data"`
}

// activity turns the audit log and the alerts into lines of a log.
type activity struct {
	// reader is the user of this connection. Its own sign-ins are left out.
	reader string
	// last is the time of the newest action, and seen are the ones from this second.
	last   int64
	seen   []string
	alerts map[string]bool
	// started is when the server did, in milliseconds.
	started int64
	// lines wait for the next report. They are nil when the log cannot be read.
	lines []nas.LogLine
}

// askActivity looks for new actions.
func (f *facts) askActivity(ctx context.Context, api *session) error {
	f.mu.Lock()
	last := f.activity.last
	f.mu.Unlock()
	// The first time, only the latest ones matter.
	filters, options := []any{}, map[string]any{"limit": firstActions, "order_by": []string{"-message_timestamp"}}
	if last > 0 {
		filters, options = []any{[]any{"message_timestamp", ">=", last}}, map[string]any{"limit": mostActions, "order_by": []string{"message_timestamp"}}
	}
	filters = append(filters, []any{"event", "in", []string{"AUTHENTICATION", "METHOD_CALL", "REBOOT", "SHUTDOWN"}})
	var actions []action
	err := api.call(ctx, &actions, "audit.query", map[string]any{
		"services": []string{"MIDDLEWARE"}, "query-filters": filters, "query-options": options,
	})
	if err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.activity.add(actions)
	return nil
}

func (a *activity) add(actions []action) {
	if a.lines == nil {
		a.lines = []nas.LogLine{}
	}
	slices.SortStableFunc(actions, func(one, other action) int { return int(one.Time - other.Time) })
	for _, entry := range actions {
		if entry.Time == a.last && slices.Contains(a.seen, entry.ID) {
			continue
		}
		if entry.Time != a.last {
			a.last, a.seen = entry.Time, nil
		}
		a.seen = append(a.seen, entry.ID)
		if line, matters := entry.line(a.reader); matters {
			a.lines = append(a.lines, line)
		}
	}
}

// addStart writes down when the server started.
func (a *activity) addStart(started date) {
	// The time can move a little with the clock.
	if a.lines == nil || started.Milliseconds-a.started < 60_000 {
		return
	}
	a.started = started.Milliseconds
	a.lines = append(a.lines, nas.LogLine{Time: started.Milliseconds / 1000 * 1_000_000, Level: nas.LevelNotice, Source: nas.TrueNAS, Text: "System started"})
}

// addAlerts also writes down what TrueNAS warns about.
func (a *activity) addAlerts(alerts []alert) {
	if a.lines == nil {
		return
	}
	for _, entry := range alerts {
		if a.alerts[entry.ID] || entry.Time.Milliseconds == 0 {
			continue
		}
		a.alerts[entry.ID] = true
		level, known := alertLevels[entry.Level]
		if !known {
			level = nas.LevelWarning
		}
		text := strings.Join(strings.Fields(html.UnescapeString(htmlTags.ReplaceAllString(entry.Text, " "))), " ")
		a.lines = append(a.lines, nas.LogLine{Time: entry.Time.Milliseconds * 1000, Level: level, Source: nas.TrueNAS, Text: text})
	}
}

// take returns the lines since the last time.
func (a *activity) take() []nas.LogLine {
	lines := a.lines
	if lines != nil {
		a.lines = []nas.LogLine{}
	}
	return lines
}

// line returns false for what is not worth a line.
func (e action) line(reader string) (nas.LogLine, bool) {
	line := nas.LogLine{Time: e.Time * 1_000_000, Level: nas.LevelInfo, Source: e.User}
	// TrueNAS itself, and pages that were opened with a ticket, have no name.
	if e.User == "" || strings.HasPrefix(e.User, ".") {
		line.Source = nas.TrueNAS
	}
	switch e.Event {
	case "REBOOT", "SHUTDOWN":
		line.Source, line.Text = nas.TrueNAS, "System is powering off"
		if e.Event == "REBOOT" {
			line.Text = "System is rebooting"
		}
		if e.Data.Reason != "" {
			line.Text += ": " + e.Data.Reason
		}
		line.Level = nas.LevelNotice
	case "AUTHENTICATION":
		if !e.Success {
			line.Level = nas.LevelWarning
			line.Text = fmt.Sprintf("Sign-in as %q from %s failed: %s", e.Data.Credentials.Data.User, e.Address, readable(e.Data.Error))
			break
		}
		how := signIns[e.Data.Credentials.Kind]
		// An order of MagiRack has a line of its own.
		if how == "" || e.User == reader || e.User == controlUser {
			return line, false
		}
		line.Text = fmt.Sprintf("Signed in from %s %s", e.Address, how)
	default:
		// The pages of TrueNAS do this all the time.
		if e.Data.Method == "auth.generate_token" && e.Success {
			return line, false
		}
		line.Text = strings.TrimRight(e.Data.Description, " :")
		if line.Text == "" {
			line.Text = e.Data.Method
		}
		// TrueNAS leaves out which service it was. Only this method is safe to show, others have secrets here.
		if e.Data.Method == "service.control" && len(e.Data.Params) > 1 {
			line.Text = strings.ToLower(fmt.Sprintf("%v service %v", e.Data.Params[0], e.Data.Params[1]))
			line.Text = strings.ToUpper(line.Text[:1]) + line.Text[1:]
		}
		switch {
		case !e.Data.Authorized:
			line.Level, line.Text = nas.LevelWarning, line.Text+" (not allowed)"
		case !e.Success:
			line.Level, line.Text = nas.LevelWarning, line.Text+" (failed)"
		}
	}
	return line, line.Text != ""
}
