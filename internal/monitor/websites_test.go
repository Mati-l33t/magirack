package monitor

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Mati-l33t/magirack/internal/sensors"
	"github.com/Mati-l33t/magirack/internal/store"
	"github.com/Mati-l33t/magirack/internal/websites"
)

func TestCertificates(t *testing.T) {
	const day = 24 * time.Hour
	at := time.Unix(1_800_000_000, 0)
	for name, test := range map[string]struct {
		life, left   time.Duration
		trusted, own bool
		want         string
		level        Health
	}{
		"new":            {90 * day, 61 * day, true, false, "", ""},
		"soon":           {90 * day, 9*day + time.Hour, true, false, "The certificate of Cloud runs out in 9 days", HealthWarning},
		"today":          {90 * day, 5*time.Hour - time.Minute, true, false, "The certificate of Cloud runs out in 5 hours", HealthWarning},
		"over":           {90 * day, -time.Hour, true, false, "The certificate of Cloud has run out", HealthFailed},
		"short, usual":   {6 * day, 3 * day, true, false, "", ""},
		"short, late":    {6 * day, 30 * time.Hour, true, false, "The certificate of Cloud runs out in 30 hours", HealthWarning},
		"not trusted":    {90 * day, 61 * day, false, false, "The certificate of Cloud is not one that browsers accept", HealthFailed},
		"own":            {3650 * day, 900 * day, false, true, "", ""},
		"own, soon over": {3650 * day, 3 * day, false, true, "The certificate of Cloud runs out in 3 days", HealthWarning},
	} {
		ends := at.Add(test.left)
		answer := websites.Answer{Certificate: &websites.Certificate{Begins: ends.Add(-test.life), Ends: ends, Trusted: test.trusted}}
		website := readWebsite(websites.Site{ID: 3, Name: "Cloud", OwnCertificate: test.own}, answer, at)
		items := attention(Sample{Time: float64(at.Unix()), Websites: []Website{*website}}, nil, DefaultRules, nil)
		switch {
		case test.want == "" && len(items) > 0:
			t.Errorf("%s: %+v", name, items)
		case test.want != "" && (len(items) != 1 || items[0].Title != test.want || items[0].Level != test.level || items[0].ID != "website/3/certificate"):
			t.Errorf("%s: %+v, want %q", name, items, test.want)
		}
	}
}

func TestWebsiteDown(t *testing.T) {
	website := Website{ID: 3, Name: "Cloud", Problem: &Problem{Title: "Error 502"}, Certificate: &WebsiteCertificate{Health: HealthFailed}}
	items := attention(Sample{Websites: []Website{website}}, nil, DefaultRules, nil)
	if len(items) != 1 || items[0].Title != "Cloud is down: Error 502" || items[0].Page != "/websites" || items[0].Source != "website/3" {
		t.Errorf("attention: %+v", items)
	}
}

func TestWatchingWebsites(t *testing.T) {
	var broken atomic.Bool
	var asked atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		if broken.Load() {
			w.WriteHeader(http.StatusBadGateway)
		}
	}))
	defer server.Close()
	site := websites.Site{ID: 1, Name: "Cloud", URL: server.URL}
	service, err := NewService(Devices{Websites: []websites.Site{site}}, nil, sensors.Reader{}, nil, store.Signs{}, nil, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	state := func() Website {
		service.mu.Lock()
		defer service.mu.Unlock()
		return service.currentWebsites()[0]
	}
	wait := func(what string, done func() bool) {
		t.Helper()
		for range 100 {
			if done() {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("waited for %s: %+v", what, state())
	}
	wait("the first answer", func() bool { return state().Delay != nil })

	// One that stays the same is not checked again, also with another icon.
	site.Icons = websites.Icons{SiteIcon: "cloud"}
	service.SetWebsites([]websites.Site{site, {ID: 2, Name: "Other", URL: server.URL}})
	if got := state(); got.SiteIcon != "cloud" || got.Delay == nil {
		t.Errorf("with an icon: %+v", got)
	}
	wait("the second website", func() bool { return asked.Load() == 2 })
	if state().Delay == nil {
		t.Error("the first website started again")
	}

	broken.Store(true)
	service.SetWebsites([]websites.Site{{ID: 1, Name: "New name", URL: server.URL}})
	wait("the problem", func() bool { return state().Problem != nil })
	if got := state(); got.Problem.Title != "Error 502" || got.Name != "New name" {
		t.Errorf("state: %+v", got)
	}
	broken.Store(false)
	wait("the end of it", func() bool { return state().Problem == nil })
}
