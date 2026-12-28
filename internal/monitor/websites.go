package monitor

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"time"

	"github.com/Mati-l33t/magirack/internal/websites"
)

const (
	websiteInterval = time.Minute
	pageWebsites    = "/websites"
	// SourceWebsite is followed by the number of the website.
	SourceWebsite = "website/"

	// Certificates are usually replaced when a third of their time is left, so
	// with less than a quarter something is wrong. Long ones get two weeks.
	certificateShare  = 0.25
	certificateNotice = 14 * 24 * time.Hour
)

// Website is a page that has to answer.
type Website struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	// Address can lack its last part, because that can have a secret.
	Address string `json:"address"`
	// Problem is set while it does not work. The other values are then old.
	Problem *Problem `json:"problem"`
	// Delay is how many milliseconds it took to answer, or nil before the first check.
	Delay       *float64            `json:"delay"`
	Certificate *WebsiteCertificate `json:"certificate"`
	websites.Icons
}

// WebsiteCertificate tells whether browsers will accept a website.
type WebsiteCertificate struct {
	Ends float64 `json:"ends"`
	// Trusted is false when it used to have a certificate that browsers know, and no longer does.
	Trusted bool   `json:"trusted"`
	Health  Health `json:"health"`
}

func (w Website) source() string {
	return SourceWebsite + fmt.Sprint(w.ID)
}

type websiteWatcher struct {
	// site has no icons, because they can change while it is watched.
	site websites.Site
	// icons needs the lock of the service.
	icons websites.Icons
	follower[Website]
}

func newWebsiteWatcher(site websites.Site, log *slog.Logger) *websiteWatcher {
	watcher := &websiteWatcher{site: site, follower: follower[Website]{
		name: "the website " + site.Name, log: log, describe: websites.Reason,
		problem: func(website *Website) **Problem { return &website.Problem },
	}}
	empty := readWebsite(site, websites.Answer{}, time.Now())
	empty.Delay = nil
	watcher.follow(empty, watcher.watch)
	return watcher
}

func (w *websiteWatcher) watch(ctx context.Context) error {
	ticker := time.NewTicker(websiteInterval)
	defer ticker.Stop()
	for {
		answer, err := websites.Check(ctx, w.site.URL)
		if err != nil {
			return err
		}
		w.receive(readWebsite(w.site, answer, time.Now()))
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func readWebsite(site websites.Site, answer websites.Answer, now time.Time) *Website {
	website := &Website{ID: site.ID, Name: site.Name, Address: site.Shown(), Delay: new(float64(answer.Delay.Microseconds()) / 1000)}
	if known := answer.Certificate; known != nil {
		certificate := &WebsiteCertificate{Ends: float64(known.Ends.Unix()), Trusted: known.Trusted || site.OwnCertificate, Health: HealthOK}
		notice := min(certificateNotice, time.Duration(float64(known.Ends.Sub(known.Begins))*certificateShare))
		switch left := known.Ends.Sub(now); {
		case left <= 0 || !certificate.Trusted:
			certificate.Health = HealthFailed
		case left < notice:
			certificate.Health = HealthWarning
		}
		website.Certificate = certificate
	}
	return website
}

func websiteAttention(website Website, now float64, f *finder) {
	if website.Problem != nil {
		f.add(website.source()+"/down", HealthFailed, "", "%s is down: %s", website.Name, website.Problem.Title)
		return
	}
	certificate := website.Certificate
	if certificate == nil || certificate.Health == HealthOK {
		return
	}
	add := func(value float64, format string, values ...any) {
		f.add(website.source()+"/certificate", certificate.Health, "", "The certificate of "+format, append([]any{website.Name}, values...)...).Value = value
	}
	switch left := certificate.Ends - now; {
	case left <= 0:
		add(1, "%s has run out")
	case !certificate.Trusted:
		add(0, "%s is not one that browsers accept")
	case left < 2*24*3600:
		add(-left, "%s runs out in %.0f hours", math.Ceil(left/3600))
	default:
		add(-left, "%s runs out in %.0f days", math.Floor(left/(24*3600)))
	}
}

// SetWebsites replaces the websites to watch. Those that stay the same go on.
func (s *Service) SetWebsites(sites []websites.Site) {
	s.connecting.Lock()
	defer s.connecting.Unlock()
	s.mu.Lock()
	before := s.websites
	s.mu.Unlock()
	watchers, icons := []*websiteWatcher{}, []websites.Icons{}
	for _, site := range sites {
		icons = append(icons, site.Icons)
		site.Icons = websites.Icons{}
		index := slices.IndexFunc(before, func(watcher *websiteWatcher) bool { return watcher.site == site })
		if index >= 0 {
			watchers = append(watchers, before[index])
		} else {
			watchers = append(watchers, newWebsiteWatcher(site, s.log))
		}
	}
	s.mu.Lock()
	for index, watcher := range watchers {
		watcher.icons = icons[index]
	}
	s.websites = watchers
	s.mu.Unlock()
	for _, watcher := range before {
		if !slices.Contains(watchers, watcher) {
			watcher.disconnect()
		}
	}
	s.refresh()
}

// HasNewCertificate tells whether a website has a certificate that browsers do
// not accept, although it used to have one that they do.
func (s *Service) HasNewCertificate(id int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.ContainsFunc(s.currentWebsites(), func(website Website) bool {
		return website.ID == id && website.Certificate != nil && !website.Certificate.Trusted
	})
}

// currentWebsites needs the lock to be held.
func (s *Service) currentWebsites() []Website {
	list := []Website{}
	for _, watcher := range s.websites {
		if latest := watcher.current(); latest != nil {
			website := *latest
			website.Icons = watcher.icons
			list = append(list, website)
		}
	}
	return list
}
