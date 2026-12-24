package monitor

import (
	"io"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/Mati-l33t/magirack/internal/images"
	"github.com/Mati-l33t/magirack/internal/omv"
	"github.com/Mati-l33t/magirack/internal/store"
)

func TestNASDisk(t *testing.T) {
	yes, no, warm, hot := true, false, 41.0, 58.0
	systems := []omv.FileSystem{{ID: "md0", Name: "data", Used: 75, Size: 100}, {ID: "sdz1", Name: "other", Used: 9, Size: 10}}
	tests := map[string]struct {
		disk   omv.Disk
		health Health
		note   string
	}{
		"healthy":     {omv.Disk{Kind: "hdd", Passed: &yes, Temperature: &warm}, HealthOK, ""},
		"hot":         {omv.Disk{Kind: "hdd", Passed: &yes, Temperature: &hot}, HealthWarning, "Running hot"},
		"warm ssd":    {omv.Disk{Kind: "ssd", Passed: &yes, Temperature: &hot}, HealthOK, ""},
		"bad sectors": {omv.Disk{Passed: &yes, BadSectors: 8}, HealthWarning, "8 bad sectors"},
		"failing":     {omv.Disk{Passed: &no, BadSectors: 8}, HealthFailed, "SMART test failed"},
		"asleep":      {omv.Disk{Asleep: true}, HealthUnknown, "Asleep"},
		"slept later": {omv.Disk{Asleep: true, Passed: &yes}, HealthOK, ""},
		"dropped":     {omv.Disk{Name: "sdb", Passed: &yes}, HealthFailed, "Dropped out of md0"},
	}
	for name, test := range tests {
		test.disk.Holds, test.disk.Size = []string{"md0", "sda"}, 1000
		got := nasDisk(test.disk, systems, map[string]string{"sdb": "md0"})
		if got.Health != test.health || got.Note != test.note {
			t.Errorf("%s: %s %q", name, got.Health, got.Note)
		}
		if got.Use != "data" || got.Used == nil || *got.Used != 750 {
			t.Errorf("%s: use = %q, used = %v", name, got.Use, got.Used)
		}
	}
	// JSON cannot write infinity.
	odd := nasDisk(omv.Disk{Holds: []string{"md0"}, Size: 1000}, []omv.FileSystem{{ID: "md0", Used: 1e18, Size: 1e-300}}, nil)
	if odd.Used == nil || *odd.Used != 1000 {
		t.Errorf("impossible numbers: used = %v", odd.Used)
	}
}

func TestArray(t *testing.T) {
	tests := []struct {
		array  omv.Array
		level  string
		state  string
		health Health
	}{
		{omv.Array{Level: "raid5", State: "clean", Action: "idle"}, "RAID 5", "healthy", HealthOK},
		{omv.Array{Level: "raid5", State: "clean", Action: "idle", Missing: 1}, "RAID 5", "degraded", HealthFailed},
		{omv.Array{Level: "raid6", State: "active", Action: "recover", Missing: 1}, "RAID 6", "rebuilding", HealthWarning},
		{omv.Array{Level: "raid1", State: "active", Action: "check"}, "RAID 1", "checking", HealthOK},
		{omv.Array{Level: "raid1", State: "inactive"}, "RAID 1", "inactive", HealthFailed},
		{omv.Array{Level: "zfs", State: "online", Action: "idle"}, "ZFS", "healthy", HealthOK},
		{omv.Array{Level: "zfs", State: "faulted", Action: "idle"}, "ZFS", "faulted", HealthFailed},
		{omv.Array{Level: "btrfs raid1", State: "active", Action: "idle"}, "Btrfs RAID 1", "healthy", HealthOK},
	}
	for _, test := range tests {
		if got := array(test.array); got.Level != test.level || got.State != test.state || got.Health != test.health {
			t.Errorf("%+v: got %s %s %s", test.array, got.Level, got.State, got.Health)
		}
	}
}

func TestContainer(t *testing.T) {
	entry := omv.Container{ID: "0123456789abcdef", Name: "media", State: "running", Status: "Up 2 days (unhealthy)", Ports: []int{6379, 8096, 9443}}
	got := container("192.0.2.20", entry, "jellyfin")
	want := []Link{{8096, "http://192.0.2.20:8096"}, {9443, "https://192.0.2.20:9443"}}
	if got.ID != "0123456789ab" || !got.Running || got.Health != HealthWarning || !slices.Equal(got.Links, want) {
		t.Errorf("got %+v", got)
	}
	if got := container("2001:db8::20", omv.Container{State: "exited", Ports: []int{80}}, ""); got.Health != HealthUnknown || got.Links[0].URL != "http://[2001:db8::20]:80" {
		t.Errorf("got %+v", got)
	}
}

func TestNASCapacity(t *testing.T) {
	nas := convert("192.0.2.20", omv.Report{
		Product: "System Product Name", Board: "X470D4U",
		FileSystems: []omv.FileSystem{
			{Name: "System", Used: 1, Size: 10}, {Name: "a", Used: 20, Size: 100},
			{Name: "b", Used: 30, Size: 200}, {Name: "pool", Type: "mergerfs", Used: 50, Size: 300},
		},
	}, nil)
	if nas.Used != 50 || nas.Capacity != 300 || nas.Model != "X470D4U" || nas.FileSystems[0].Name != "pool" {
		t.Errorf("got %+v", nas)
	}
}

func TestNASProblem(t *testing.T) {
	watcher := newNASWatcher(nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if watcher.current() != nil {
		t.Fatal("nothing is connected yet")
	}
	watcher.latest = emptyNAS()
	watcher.receive(convert("192.0.2.20", omv.Report{Name: "nas"}, nil))
	watcher.fail(omv.ErrUnreachable)
	if watcher.current().Problem != nil {
		t.Error("one lost connection is not a problem yet")
	}
	watcher.fail(omv.ErrUnreachable)
	items := attention(Sample{NAS: watcher.current()}, nil, DefaultRules, nil)
	if watcher.current().Name != "nas" || len(items) != 1 || items[0].Title != "OpenMediaVault does not respond" {
		t.Errorf("attention = %+v", items)
	}
	back := convert("192.0.2.20", omv.Report{Name: "nas", Log: []omv.LogLine{}}, nil)
	back.Crashed = true
	watcher.receive(back)
	if watcher.current().Problem != nil {
		t.Error("a new report has to clear the problem")
	}
	items = attention(Sample{NAS: watcher.current()}, nil, DefaultRules, nil)
	if len(items) != 1 || items[0].Page != pageNASLogs || items[0].Level != HealthWarning {
		t.Errorf("attention after a crash = %+v", items)
	}
}

func TestNASCustomize(t *testing.T) {
	media := store.NASItem{Kind: "container", Name: "media"}
	desktop := store.NASItem{Kind: "vm", Name: "desktop"}
	nas := &NAS{
		Containers: []Container{{Name: "media", Icon: "found", Running: true, Health: HealthWarning}, {Name: "desktop", Running: true, Health: HealthOK}, {Name: "archive"}, {Name: "Games", Running: true}},
		Machines:   []Machine{{Name: "desktop", Kind: "vm"}},
	}
	profiles := &Profiles{}
	profiles.setNAS(media, store.Profile{Name: "Films", Icon: "own", Apps: []store.App{{Name: "Films", URL: "https://films.example.org"}}})
	profiles.setNAS(desktop, store.Profile{Name: "Office"})
	changed := nas.customize(profiles)
	order := []string{}
	for _, container := range changed.Containers {
		order = append(order, container.Name)
	}
	if !slices.Equal(order, []string{"desktop", "media", "Games", "archive"}) {
		t.Errorf("order: %q", order)
	}
	if first := changed.Containers[1]; first.Title != "Films" || first.OwnIcon != "own" || first.Name != "media" || first.Icon != "found" || len(first.Apps) != 1 {
		t.Errorf("container: %+v", first)
	}
	if second := changed.Containers[0]; second.Title != "" || second.Apps == nil {
		t.Errorf("a container took over the name of a machine: %+v", second)
	}
	if changed.Machines[0].Title != "Office" || nas.Containers[0].Title != "" {
		t.Error("the machine was not changed, or the original was")
	}
	if list := attention(Sample{NAS: changed}, nil, DefaultRules, nil); len(list) != 1 || !strings.HasSuffix(list[0].Title, ": Films") {
		t.Errorf("alerts: %+v", list)
	}
	if !nas.Has(media) || !nas.Has(desktop) || nas.Has(store.NASItem{Kind: "lxc", Name: "desktop"}) || (*NAS)(nil).Has(media) {
		t.Error("wrong answer to what is on the NAS")
	}
	if (*NAS)(nil).customize(profiles) != nil {
		t.Error("there is a NAS that does not exist")
	}
}

type fakeImages struct{ tracked []images.Image }

func (f *fakeImages) Track(list []images.Image) { f.tracked = list }

func (f *fakeImages) Version(image images.Image) string { return image.Version }

func (f *fakeImages) Find(image images.Image) *images.Update {
	return map[string]*images.Update{
		"app:latest": {ID: "new", Version: "1.3"}, "again:latest": {ID: "other", Version: "2.0", Rebuild: true}, "later:latest": {ID: "third", Pending: true},
	}[image.Name]
}

func TestAppUpdates(t *testing.T) {
	checker := &fakeImages{}
	watcher := newNASWatcher(nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	watcher.images = checker
	build := func(version string) *omv.Build {
		return &omv.Build{Digests: []string{"x"}, Architecture: "amd64", Created: 7, Labels: map[string]string{"org.opencontainers.image.version": version}}
	}
	report := omv.Report{Containers: []omv.Container{
		{Name: "again", Image: "again:latest", Build: build("2.0")}, {Name: "app", Image: "app:latest", Build: build("v1.2")}, {Name: "own", Image: "own"},
		{Name: "later", Image: "later:latest", Build: build("1")},
	}}
	nas := convert("192.0.2.9", report, nil)
	watcher.findUpdates(report, nas)
	if len(checker.tracked) != 3 || !nas.Outdated {
		t.Errorf("tracked %+v, outdated %v", checker.tracked, nas.Outdated)
	}
	profiles := &Profiles{}
	profiles.setNAS(store.NASItem{Kind: "container", Name: "app"}, store.Profile{Name: "My app"})
	want := []AppUpdate{{Key: "nas/app", ID: "new", App: "My app", From: "1.2", To: "1.3", Page: "/storage/container/app"}}
	if got := (Sample{NAS: nas.customize(profiles)}).AppUpdates(); !slices.Equal(got, want) {
		t.Errorf("updates = %+v", got)
	}
}
