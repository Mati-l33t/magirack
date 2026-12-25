package images

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/Mati-l33t/magirack/internal/registry"
)

type fakeRegistry struct {
	digest  string
	version string
	// tags are the digests of numbered versions.
	tags map[string]string
	err  error
	// broken makes the numbered versions fail.
	broken    bool
	asked     int
	described int
}

func (f *fakeRegistry) Digest(_ context.Context, image registry.Reference) (string, error) {
	if f.broken && image.Tag != "" && f.tags[image.Tag] != "" {
		return "", errors.New("timeout")
	}
	if digest := f.tags[image.Tag]; digest != "" {
		return digest, nil
	}
	f.asked++
	return f.digest, f.err
}

func (f *fakeRegistry) Describe(context.Context, registry.Reference, string, string) (registry.Image, error) {
	f.described++
	return registry.Image{Labels: map[string]string{"org.opencontainers.image.version": f.version}, Created: 5}, nil
}

func (f *fakeRegistry) Tags(context.Context, registry.Reference) ([]string, error) {
	return []string{"1.0.0", "1.2.0"}, nil
}

type fakeSettings map[string][]byte

func (f fakeSettings) Setting(key string, value any) (bool, error) {
	if f[key] == nil {
		return false, nil
	}
	return true, json.Unmarshal(f[key], value)
}

func (f fakeSettings) SaveSetting(key string, value any) (err error) {
	f[key], err = json.Marshal(value)
	return err
}

func newChecker(t *testing.T, source Registry, settings Settings, now *time.Time) *Checker {
	t.Helper()
	checker, err := NewChecker(source, settings, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	checker.now = func() time.Time { return *now }
	return checker
}

func TestChecker(t *testing.T) {
	source, settings, now, ctx := &fakeRegistry{digest: "new", version: "1.1"}, fakeSettings{}, time.Unix(1_800_000_000, 0), context.Background()
	checker := newChecker(t, source, settings, &now)
	old := Image{Name: "owner/app:latest", Digests: []string{"old"}, Architecture: "amd64", Version: "1.0"}
	current := old
	current.Digests = []string{"older", "new"}
	built := Image{Name: "own", Architecture: "amd64"}

	// The image that is up to date comes first, and must not hide the other one.
	checker.Track("nas", []Image{current, old, built})
	checker.check(ctx)
	if got := checker.Find(old); got == nil || *got != (Update{ID: "new", Version: "1.1", Created: 5}) {
		t.Fatalf("update = %+v", got)
	}
	if checker.Find(current) != nil || checker.Find(built) != nil {
		t.Error("there is an update for an image that needs none")
	}
	old.Version = "1.1"
	if got := checker.Find(old); got == nil || !got.Rebuild {
		t.Errorf("the same version is not a rebuild: %+v", got)
	}

	checker.check(ctx)
	now = now.Add(checkInterval)
	checker.check(ctx)
	if source.asked != 2 || source.described != 1 {
		t.Errorf("asked %d times and described %d times, want 2 and 1", source.asked, source.described)
	}

	checker.Check()
	if !checker.Status().Checking {
		t.Error("the search that was asked for does not show")
	}
	checker.check(ctx)
	if source.asked != 3 || checker.Status().Checking {
		t.Errorf("asked %d times after the button, want 3", source.asked)
	}

	// A registry that fails takes nothing away, and is asked again sooner.
	source.err = errors.New("offline")
	now = now.Add(checkInterval)
	checker.check(ctx)
	if checker.Find(old) == nil {
		t.Error("the update is gone after a failure")
	}
	now = now.Add(retryInterval)
	checker.check(ctx)
	if source.asked != 5 {
		t.Errorf("asked %d times, want 5", source.asked)
	}

	restarted := newChecker(t, source, settings, &now)
	if restarted.Find(old) == nil {
		t.Error("the update is gone after a restart")
	}
	if err := restarted.SetAutomatic(false); err != nil {
		t.Fatal(err)
	}
	restarted.Track("nas", []Image{old})
	restarted.Check()
	restarted.check(ctx)
	if source.asked != 5 || restarted.Find(old) != nil || restarted.Status().Automatic {
		t.Error("it still works although it is turned off")
	}
}

func TestVersionsWithoutLabels(t *testing.T) {
	source, settings, now := &fakeRegistry{digest: "new", tags: map[string]string{"1.2.0": "new", "1.0.0": "old"}}, fakeSettings{}, time.Unix(1_800_000_000, 0)
	checker := newChecker(t, source, settings, &now)
	silent := Image{Name: "owner/app", Digests: []string{"old"}}
	checker.Track("nas", []Image{silent})
	checker.check(context.Background())
	if got := checker.Find(silent); checker.Version(silent) != "1.0.0" || got == nil || got.Version != "1.2.0" || got.Rebuild {
		t.Errorf("%q, update = %+v", checker.Version(silent), got)
	}
	if restarted := newChecker(t, source, settings, &now); restarted.Version(silent) != "1.0.0" {
		t.Error("the version is gone after a restart")
	}
}

func TestFailedSearchIsRepeated(t *testing.T) {
	source, now := &fakeRegistry{digest: "old", tags: map[string]string{"1.0.0": "old", "1.2.0": "other"}, broken: true}, time.Unix(1_800_000_000, 0)
	checker := newChecker(t, source, fakeSettings{}, &now)
	silent := Image{Name: "owner/app", Digests: []string{"old"}}
	checker.Track("nas", []Image{silent})
	checker.check(context.Background())
	if got := checker.Version(silent); got != "" {
		t.Errorf("version = %q", got)
	}
	source.broken = false
	now = now.Add(checkInterval)
	checker.check(context.Background())
	if got := checker.Version(silent); got != "1.0.0" {
		t.Errorf("after a failure the version is %q", got)
	}
}

// Somebody who updates to a version from after the last search must not get
// the older one as an update.
func TestUpdatedContainer(t *testing.T) {
	source, now := &fakeRegistry{digest: "second"}, time.Unix(1_800_000_000, 0)
	checker := newChecker(t, source, fakeSettings{}, &now)
	app := Image{Name: "owner/app", Digests: []string{"first"}, Version: "1"}
	checker.Track("nas", []Image{app})
	checker.check(context.Background())
	if checker.Find(app) == nil {
		t.Fatal("there is no update")
	}
	source.digest, app.Digests = "third", []string{"third"}
	checker.Track("nas", []Image{app})
	if got := checker.Find(app); got != nil {
		t.Errorf("an older version is an update: %+v", got)
	}
	asked := source.asked
	for range 3 {
		checker.check(context.Background())
		checker.Track("nas", []Image{app})
	}
	if got := checker.Find(app); got != nil || source.asked != asked+1 {
		t.Errorf("after %d more searches: %+v", source.asked-asked, got)
	}
}

func TestPinnedImages(t *testing.T) {
	source, now := &fakeRegistry{digest: "same"}, time.Unix(1_800_000_000, 0)
	checker := newChecker(t, source, fakeSettings{}, &now)
	pinned := Image{Name: "owner/app:1.0.0", Digests: []string{"same"}}
	checker.Track("nas", []Image{pinned})
	checker.check(context.Background())
	if got := checker.Find(pinned); got == nil || got.Tag != "1.2.0" || got.ID != "1.2.0" {
		t.Errorf("update = %+v", got)
	}
}

func TestStatus(t *testing.T) {
	source, now := &fakeRegistry{err: registry.ErrPrivate}, time.Unix(1_800_000_000, 0)
	checker := newChecker(t, source, fakeSettings{}, &now)
	checker.Track("nas", []Image{{Name: "owner/secret", Digests: []string{"x"}}})
	if status := checker.Status(); len(status.Private) != 0 || status.CheckedAt != nil || status.Images != 1 {
		t.Errorf("before: %+v", status)
	}
	checker.check(context.Background())
	if status := checker.Status(); !slices.Equal(status.Private, []string{"owner/secret"}) || len(status.Silent) != 0 || status.CheckedAt != nil {
		t.Errorf("after: %+v", status)
	}
	source.err = errors.New("offline")
	checker.Check()
	checker.check(context.Background())
	if status := checker.Status(); len(status.Private) != 0 || !slices.Equal(status.Silent, []string{"owner/secret"}) {
		t.Errorf("offline: %+v", status)
	}
}

// slowRegistry never answers.
type slowRegistry struct {
	fakeRegistry
}

func (s *slowRegistry) Digest(ctx context.Context, _ registry.Reference) (string, error) {
	s.asked++
	<-ctx.Done()
	return "", ctx.Err()
}

func TestSlowRegistry(t *testing.T) {
	source, now := &slowRegistry{}, time.Unix(1_800_000_000, 0)
	checker := newChecker(t, source, fakeSettings{}, &now)
	checker.patience = 10 * time.Millisecond
	checker.Track("nas", []Image{{Name: "owner/slow", Digests: []string{"x"}}})
	for range 3 {
		checker.check(context.Background())
	}
	if source.asked != 1 {
		t.Errorf("asked %d times in a row, want a break after the first", source.asked)
	}
	now = now.Add(retryInterval)
	checker.check(context.Background())
	if source.asked != 2 {
		t.Errorf("asked %d times, want another try after the break", source.asked)
	}
}
