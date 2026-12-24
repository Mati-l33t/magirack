package alerts

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Mati-l33t/magirack/internal/monitor"
	"github.com/Mati-l33t/magirack/internal/store"
)

// bench is a watch with a clock that only moves when a test says so.
type bench struct {
	t        *testing.T
	database *store.Store
	sender   *Sender
	watch    *Watch
	now      time.Time
	// answering is the state of the server "1.pve".
	answering map[string]bool
}

func newBench(t *testing.T) *bench {
	t.Helper()
	database, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	b := &bench{t: t, database: database, now: time.Date(2026, 5, 4, 12, 0, 0, 0, time.UTC), answering: map[string]bool{"1.pve": true}}
	b.restart()
	b.sender.targets = []Target{{ID: "all", Kind: "webhook"}, {ID: "serious", Kind: "webhook", Serious: true}}
	return b
}

func (b *bench) restart() {
	b.t.Helper()
	log := slog.New(slog.DiscardHandler)
	var targets []Target
	if b.sender != nil {
		targets = b.sender.targets
	}
	var err error
	if b.sender, err = NewSender(b.database, log); err != nil {
		b.t.Fatal(err)
	}
	b.sender.targets = targets
	if b.watch, err = NewWatch(b.database, b.sender, log); err != nil {
		b.t.Fatal(err)
	}
	b.watch.now = func() time.Time { return b.now }
	b.watch.options.Quiet.Zone = "UTC"
}

// pass lets time go by while the given things need attention.
func (b *bench) pass(length time.Duration, items ...monitor.Attention) monitor.Sample {
	var sample monitor.Sample
	for end := b.now.Add(length); b.now.Before(end); {
		b.now = b.now.Add(10 * time.Second)
		sample = monitor.Sample{
			Hosts: []monitor.Host{{ID: "1.pve", Name: "pve"}}, Answering: b.answering, Attention: slices.Clone(items),
		}
		b.watch.Observe(&sample)
	}
	return sample
}

// sent returns the titles of the messages to a target and forgets them.
func (b *bench) sent(target string) string {
	var titles []string
	current := b.sender.stateOf(target)
	for _, delivery := range current.waiting {
		titles = append(titles, delivery.message.title())
	}
	current.waiting = nil
	return strings.Join(titles, " | ")
}

func (b *bench) expect(name, all, serious string) {
	b.t.Helper()
	if got := b.sent("all"); got != all {
		b.t.Errorf("%s: messages = %q, want %q", name, got, all)
	}
	if got := b.sent("serious"); got != serious {
		b.t.Errorf("%s: serious messages = %q, want %q", name, got, serious)
	}
}

func (b *bench) remembered() string {
	b.t.Helper()
	list, err := b.watch.List(0, b.now.Unix())
	if err != nil {
		b.t.Fatal(err)
	}
	var lines []string
	for _, alert := range list {
		length := "open"
		if alert.EndedAt != nil {
			length = (time.Duration(*alert.EndedAt-alert.StartedAt) * time.Second).String()
		}
		lines = append(lines, alert.Level+" "+alert.Title+" "+length)
	}
	return strings.Join(lines, " | ")
}

func hot(title string, value float64) monitor.Attention {
	return monitor.Attention{ID: "1.pve/cpu:0", Host: "1.pve", Source: "1.pve", Level: monitor.HealthWarning, Title: title, Value: value}
}

func failedBackups(names ...string) monitor.Attention {
	return monitor.Attention{
		ID: "1.pve/backup-failed", Host: "1.pve", Source: "1.pve", Level: monitor.HealthFailed,
		Title: "Last backup failed: " + strings.Join(names, ", "), Subjects: names,
	}
}

func TestMessagesWait(t *testing.T) {
	b := newBench(t)
	b.pass(10*time.Second, hot("CPU 1 is at 86 °C", 86))
	b.pass(2 * time.Minute)
	if got := b.remembered(); got != "" {
		t.Errorf("a short moment is remembered: %s", got)
	}

	b.pass(time.Minute, hot("CPU 1 is at 86 °C", 86))
	b.expect("too early", "", "")
	b.pass(time.Minute, hot("CPU 1 is at 91 °C", 91))
	sample := b.pass(time.Minute, hot("CPU 1 is at 88 °C", 88))
	b.expect("after the wait", "pve: CPU 1 is at 91 °C", "")
	if age := float64(b.now.Unix()) - sample.Attention[0].Since; age != 170 {
		t.Errorf("it is there for %v seconds", age)
	}
	b.pass(10 * time.Minute)
	b.expect("at the end", "Solved: pve: CPU 1 is at 91 °C", "")
	if got := b.remembered(); got != "warning CPU 1 is at 91 °C 2m50s" {
		t.Errorf("remembered = %s", got)
	}
}

func TestPausesDoNotEndAnAlert(t *testing.T) {
	b := newBench(t)
	b.pass(3*time.Minute, hot("hot", 90))
	b.pass(40 * time.Second)
	b.pass(time.Minute, hot("hot", 90))
	b.answering = map[string]bool{"1.pve": false}
	b.pass(time.Hour)
	b.answering = map[string]bool{"1.pve": true}
	b.pass(30*time.Second, hot("hot", 90))
	b.expect("one alert", "pve: hot", "")

	b.restart()
	b.answering = map[string]bool{"1.pve": false}
	b.pass(5 * time.Minute)
	b.answering = map[string]bool{"1.pve": true}
	b.pass(5*time.Minute, hot("hot", 90))
	b.expect("after a restart", "", "")

	b.answering = map[string]bool{}
	b.pass(time.Minute)
	b.expect("a removed server", "", "")
	if got := b.remembered(); !strings.HasPrefix(got, "warning hot 1h") {
		t.Errorf("remembered = %s", got)
	}
}

func TestMoreOfTheSame(t *testing.T) {
	b := newBench(t)
	b.pass(5*time.Minute, failedBackups("dns"))
	b.expect("the first", "pve: Last backup failed: dns", "pve: Last backup failed: dns")
	b.pass(5*time.Minute, failedBackups("dns", "wiki"))
	b.expect("another name", "pve: Last backup failed: dns, wiki", "pve: Last backup failed: dns, wiki")
	b.pass(5*time.Minute, failedBackups("wiki"))
	b.expect("one less", "", "")
	b.restart()
	b.pass(5*time.Minute, failedBackups("wiki"))
	b.expect("after a restart", "", "")

	worse := hot("full", 1)
	b.pass(5*time.Minute, failedBackups("wiki"), worse)
	b.expect("a warning", "pve: full", "")
	worse.Level = monitor.HealthFailed
	b.pass(time.Minute, failedBackups("wiki"), worse)
	b.expect("it gets serious", "pve: full", "pve: full")
}

func TestMessagesAreCollected(t *testing.T) {
	b := newBench(t)
	b.pass(30*time.Second, hot("hot", 90))
	b.pass(3*time.Minute, hot("hot", 90), failedBackups("dns"))
	b.expect("two at once", "2 new alerts", "pve: Last backup failed: dns")
}

func TestQuietHours(t *testing.T) {
	b := newBench(t)
	b.watch.options.Quiet = Quiet{On: true, From: 23 * 60, To: 7 * 60, Urgent: true, Zone: "UTC"}
	b.now = time.Date(2026, 5, 4, 23, 30, 0, 0, time.UTC)
	b.pass(time.Hour, hot("hot", 90))
	b.expect("at night", "", "")
	b.pass(time.Hour, hot("hot", 90), failedBackups("dns"))
	b.expect("a serious one", "pve: Last backup failed: dns", "pve: Last backup failed: dns")
	b.pass(time.Hour, hot("hot", 90))
	b.expect("solved at night", "", "")
	b.pass(5*time.Hour, hot("hot", 90))
	b.expect("in the morning", "pve: hot | Solved: pve: Last backup failed: dns", "Solved: pve: Last backup failed: dns")
}

func TestMute(t *testing.T) {
	b := newBench(t)
	b.pass(time.Minute, failedBackups("dns"))
	if err := b.watch.Mute("1.pve/backup-failed", 0); err != nil {
		t.Fatal(err)
	}
	if err := b.watch.Mute("unknown", 0); err != ErrNoAlert {
		t.Errorf("error = %v", err)
	}
	b.restart()
	if sample := b.pass(time.Hour, failedBackups("dns")); sample.Attention[0].Muted == nil {
		t.Error("it is not muted")
	}
	b.expect("muted", "", "")
	if sample := b.pass(time.Hour, failedBackups("dns", "wiki")); sample.Attention[0].Muted != nil {
		t.Error("another name is hidden too")
	}
	b.expect("another name", "pve: Last backup failed: dns, wiki", "pve: Last backup failed: dns, wiki")

	b.pass(5*time.Minute, hot("hot", 90))
	b.sent("all")
	if err := b.watch.Mute("1.pve/cpu:0", 1); err != nil {
		t.Fatal(err)
	}
	b.pass(5 * time.Minute)
	b.pass(30*time.Minute, hot("hot again", 90))
	b.pass(50*time.Minute, hot("hot again", 90))
	if got := b.sent("all"); got != "pve: hot again" {
		t.Errorf("after the time is over: %q", got)
	}
}

func TestQuietAcrossMidnight(t *testing.T) {
	quiet := Quiet{On: true, From: 22 * 60, To: 6 * 60, Zone: "Europe/Helsinki"}
	for hour, want := range map[int]bool{18: false, 19: true, 23: true, 2: true, 3: false, 12: false} {
		// Helsinki is three hours ahead in summer.
		if got := quiet.includes(time.Date(2026, 7, 1, hour, 0, 0, 0, time.UTC)); got != want {
			t.Errorf("%d:00 UTC: %v, want %v", hour, got, want)
		}
	}
}

func TestServices(t *testing.T) {
	type received struct {
		path   string
		header http.Header
		body   []byte
	}
	var got received
	status := http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if strings.HasSuffix(r.URL.Path, "/getUpdates") {
			w.Write([]byte(`{"ok":true,"result":[{"message":{"chat":{"id":-77}}}]}`))
			return
		}
		got = received{r.URL.Path, r.Header, body}
		w.WriteHeader(status)
	}))
	defer server.Close()
	b := newBench(t)
	b.sender.targets = nil

	tests := []struct {
		target Target
		path   string
		// field is a value that has to be in the body.
		field, want string
		header      string
	}{
		{Target{Kind: "ntfy", Address: server.URL + "/rack", Secret: "tk"}, "/", "topic", "rack", "Authorization"},
		{Target{Kind: "discord", Address: server.URL + "/api/webhooks/1/x"}, "/api/webhooks/1/x", "username", "MagiRack", ""},
		{Target{Kind: "gotify", Address: server.URL + "/", Secret: "key"}, "/message", "title", "MagiRack can reach you", "X-Gotify-Key"},
		{Target{Kind: "telegram", Address: server.URL, Secret: "12:ab"}, "/bot12:ab/sendMessage", "chat_id", "-77", ""},
		{Target{Kind: "webhook", Address: server.URL + "/hook", Secret: "s"}, "/hook", "event_type", "test", "X-Webhook-Timestamp"},
	}
	for _, test := range tests {
		if err := b.sender.Add(t.Context(), test.target, DefaultOptions); err != nil {
			t.Errorf("%s: %v", test.target.Kind, err)
			continue
		}
		var body map[string]any
		if err := json.Unmarshal(got.body, &body); err != nil {
			t.Fatal(err)
		}
		if got.path != test.path || body[test.field] != test.want || test.header != "" && got.header.Get(test.header) == "" {
			t.Errorf("%s: path %s, body %s", test.target.Kind, got.path, got.body)
		}
	}

	code := hmac.New(sha256.New, []byte("s"))
	code.Write([]byte(got.header.Get("X-Webhook-Timestamp") + "." + string(got.body)))
	if got.header.Get("X-Webhook-Signature-V2") != hex.EncodeToString(code.Sum(nil)) {
		t.Error("the signature of the webhook is wrong")
	}

	list := b.sender.Targets()
	if text, _ := json.Marshal(list); len(list) != len(tests) || strings.Contains(string(text), "/hook") || strings.Contains(string(text), "tk") {
		t.Errorf("targets = %s", text)
	}
	status = http.StatusUnauthorized
	if err := b.sender.Test(t.Context(), list[0].ID, DefaultOptions); err == nil || b.sender.Targets()[0].Problem == "" {
		t.Errorf("a refused message is not noticed: %v", err)
	}
	status = http.StatusFound
	if err := b.sender.Add(t.Context(), Target{Kind: "webhook", Address: server.URL}, DefaultOptions); err == nil {
		t.Error("a redirect is followed")
	}
	for _, address := range []string{"", "ftp://192.0.2.1", "file:///etc/passwd", "192.0.2.1/hook"} {
		if err := b.sender.Add(t.Context(), Target{Kind: "webhook", Address: address}, DefaultOptions); err != errAddress {
			t.Errorf("%q: %v", address, err)
		}
	}
	if len(b.sender.Targets()) != len(tests) {
		t.Error("a place that does not work is saved")
	}
}

func TestDeliveryTriesAgain(t *testing.T) {
	tries := make(chan int, 10)
	count := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		count++
		if count == 1 {
			w.WriteHeader(http.StatusInternalServerError)
		}
		tries <- count
	}))
	defer server.Close()
	pause := retries[0]
	retries[0] = 0
	defer func() { retries[0] = pause }()

	b := newBench(t)
	b.sender.targets = []Target{{ID: "a", Kind: "webhook", Address: server.URL}}
	b.sender.Start(func() error { return nil })
	defer b.sender.Close()
	b.sender.Send(Message{Event: EventAlert, At: time.Now(), Alerts: []store.Alert{{Level: "failed", Title: "x"}}}, DefaultOptions)
	for range 2 {
		select {
		case <-tries:
		case <-time.After(20 * time.Second):
			t.Fatal("the message is not sent again")
		}
	}
}

func TestTexts(t *testing.T) {
	at := time.Date(2026, 5, 4, 12, 0, 0, 0, time.UTC)
	ended := at.Add(-5 * time.Minute).Unix()
	one := store.Alert{Device: "pve", Title: "CPU 1 is at 91 °C", Level: "warning", Page: "/server/1.pve", StartedAt: at.Add(-3 * time.Hour).Unix(), EndedAt: &ended}
	message := Message{Event: EventAlert, Alerts: []store.Alert{one}, At: at, zone: time.UTC, link: "https://rack.example/"}
	if message.text() != "Since 09:00." || message.address() != "https://rack.example/#/server/1.pve" {
		t.Errorf("alert = %q, %q", message.text(), message.address())
	}
	message.Event = EventSolved
	if message.title() != "Solved: pve: CPU 1 is at 91 °C" || message.text() != "It took 2 h 55 min." {
		t.Errorf("solved = %q, %q", message.title(), message.text())
	}
}
