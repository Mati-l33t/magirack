package update

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"sync"
	"time"
)

const (
	firstCheck     = time.Minute
	checkInterval  = 12 * time.Hour
	requestTimeout = 20 * time.Second

	// startLimit is how long the installer may take to pick up a request.
	startLimit = 30 * time.Second
	// installLimit is longer than the installer itself allows.
	installLimit = installTimeout + time.Minute

	setting = "updates"
)

var (
	ErrNothingNew   = errors.New("there is no newer version")
	ErrNotSupported = errors.New("this installation cannot update itself")
)

// Messages for the browser.
const (
	notStarted  = "the updater did not start, see journalctl -u magirack-update"
	interrupted = "the update was interrupted, see journalctl -u magirack-update"
	checkFailed = "looking for updates failed, see the MagiRack log"
)

// Paths connect the app to the installer.
type Paths struct {
	// Request is written by the app to start the installer. It is empty when
	// there is no installer, for example in a container image.
	Request string
	// Progress is written by the installer.
	Progress string
}

// Settings stores the choice of the owner.
type Settings interface {
	Setting(key string, value any) (bool, error)
	SaveSetting(key string, value any) error
}

type choice struct {
	Automatic bool `json:"automatic"`
}

// Checker looks for new releases while the app runs.
type Checker struct {
	version  Version
	paths    Paths
	settings Settings
	log      *slog.Logger
	http     *http.Client
	address  string

	mu          sync.Mutex
	latest      *Release
	checkedAt   time.Time
	problem     string
	requestedAt time.Time
}

func NewChecker(version Version, paths Paths, settings Settings, log *slog.Logger) *Checker {
	if _, err := releaseKey(); err != nil {
		paths.Request = ""
	}
	return &Checker{
		version:  version,
		paths:    paths,
		settings: settings,
		log:      log,
		http:     &http.Client{Timeout: requestTimeout},
		address:  latestRelease,
	}
}

// Status is what the browser shows.
type Status struct {
	Version string `json:"version"`
	// Automatic is whether the app looks for updates by itself.
	Automatic bool `json:"automatic"`
	// CheckedAt is a Unix time, or nil before the first check.
	CheckedAt *int64 `json:"checkedAt"`
	Problem   string `json:"problem"`
	// Available is nil when there is nothing newer.
	Available *Available `json:"available"`
	// Installable is whether the button works on this installation.
	Installable bool      `json:"installable"`
	Progress    *Progress `json:"progress"`
}

type Available struct {
	Version     string `json:"version"`
	Page        string `json:"page"`
	PublishedAt *int64 `json:"publishedAt"`
}

func (c *Checker) Status() (Status, error) {
	automatic, err := c.automatic()
	if err != nil {
		return Status{}, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	status := Status{
		Version:     c.version.String(),
		Automatic:   automatic,
		CheckedAt:   unix(c.checkedAt),
		Problem:     c.problem,
		Installable: c.paths.Request != "",
		Progress:    c.progress(time.Now()),
	}
	if c.newer() {
		status.Available = &Available{
			Version:     c.latest.Version.String(),
			Page:        c.latest.Page,
			PublishedAt: unix(c.latest.PublishedAt),
		}
	}
	return status, nil
}

func (c *Checker) newer() bool {
	return c.latest != nil && c.latest.Version.NewerThan(c.version)
}

// progress also notices an installer that never started or never finished.
func (c *Checker) progress(now time.Time) *Progress {
	if c.paths.Request == "" {
		return nil
	}
	current := readProgress(c.paths.Progress)
	if current == nil || current.StartedAt < c.requestedAt.Unix() {
		if c.requestedAt.IsZero() {
			return nil
		}
		current = &Progress{State: StateWaiting, StartedAt: c.requestedAt.Unix()}
		if c.latest != nil {
			current.Version = c.latest.Version.String()
		}
		if now.Sub(c.requestedAt) > startLimit {
			current.State, current.Error = StateFailed, notStarted
		}
	}
	if current.State == StateInstalling && now.Sub(time.Unix(current.StartedAt, 0)) > installLimit {
		current.State, current.Error = StateFailed, interrupted
	}
	return current
}

func (c *Checker) automatic() (bool, error) {
	saved := choice{Automatic: true}
	_, err := c.settings.Setting(setting, &saved)
	return saved.Automatic, err
}

func (c *Checker) SetAutomatic(automatic bool) error {
	return c.settings.SaveSetting(setting, choice{Automatic: automatic})
}

// Check asks GitHub for the newest release.
func (c *Checker) Check(ctx context.Context) {
	found, err := latest(ctx, c.http, c.address)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.checkedAt, c.problem = time.Now(), ""
	switch {
	case err == nil:
		c.latest = found
	case errors.Is(err, ErrNoRelease):
		c.latest, c.problem = nil, ErrNoRelease.Error()
	case errors.Is(err, ErrOffline):
		c.problem = ErrOffline.Error()
		c.log.Info("looking for updates", "error", err)
	default:
		c.problem = checkFailed
		c.log.Warn("looking for updates", "error", err)
	}
}

// Run looks for updates until the context ends.
func (c *Checker) Run(ctx context.Context) {
	timer := time.NewTimer(firstCheck)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		if automatic, err := c.automatic(); err != nil {
			c.log.Warn("reading the update setting", "error", err)
		} else if automatic {
			c.Check(ctx)
		}
		timer.Reset(checkInterval)
	}
}

// Install asks the installer to start. The request has no content: the
// installer finds the newest release itself and does not trust the app.
func (c *Checker) Install() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.paths.Request == "" {
		return ErrNotSupported
	}
	if !c.newer() {
		return ErrNothingNew
	}
	now := time.Now()
	if current := c.progress(now); current != nil && (current.State == StateWaiting || current.State == StateInstalling) {
		return nil
	}
	if err := os.WriteFile(c.paths.Request, []byte(now.Format(time.RFC3339Nano)+"\n"), 0o600); err != nil {
		return err
	}
	c.requestedAt = now
	return nil
}
