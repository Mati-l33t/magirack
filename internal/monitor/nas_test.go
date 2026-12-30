package monitor

import (
	"errors"
	"io"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/Mati-l33t/magirack/internal/images"
	"github.com/Mati-l33t/magirack/internal/nas"
	"github.com/Mati-l33t/magirack/internal/store"
)

func TestNASDisk(t *testing.T) {
	yes, no, warm, hot := true, false, 41.0, 58.0
	systems := []nas.FileSystem{{ID: "md0", Name: "data", Used: 75, Size: 100}, {ID: "sdz1", Name: "other", Used: 9, Size: 10}}
	tests := map[string]struct {
		disk   nas.Disk
		health Health
		note   string
	}{
		"healthy":     {nas.Disk{Kind: "hdd", Passed: &yes, Temperature: &warm}, HealthOK, ""},
		"hot":         {nas.Disk{Kind: "hdd", Passed: &yes, Temperature: &hot}, HealthWarning, "Running hot"},
		"warm ssd":    {nas.Disk{Kind: "ssd", Passed: &yes, Temperature: &hot}, HealthOK, ""},
		"bad sectors": {nas.Disk{Passed: &yes, BadSectors: 8}, HealthWarning, "8 bad sectors"},
		"failing":     {nas.Disk{Passed: &no, BadSectors: 8}, HealthFailed, "SMART test failed"},
		"asleep":      {nas.Disk{Asleep: true}, HealthUnknown, "Asleep"},
		"slept later": {nas.Disk{Asleep: true, Passed: &yes}, HealthOK, ""},
		"trouble":     {nas.Disk{Trouble: "Uncorrected errors", Passed: &yes}, HealthWarning, "Uncorrected errors"},
		"dropped":     {nas.Disk{Name: "sdb", Passed: &yes}, HealthFailed, "Dropped out of md0"},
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
	odd := nasDisk(nas.Disk{Holds: []string{"md0"}, Size: 1000}, []nas.FileSystem{{ID: "md0", Used: 1e18, Size: 1e-300}}, nil)
	if odd.Used == nil || *odd.Used != 1000 {
		t.Errorf("impossible numbers: used = %v", odd.Used)
	}
}

func TestArray(t *testing.T) {
	tests := []struct {
		array  nas.Array
		level  string
		state  string
		health Health
	}{
		{nas.Array{Level: "raid5", State: "clean", Action: "idle"}, "RAID 5", "healthy", HealthOK},
		{nas.Array{Level: "raid5", State: "clean", Action: "idle", Missing: 1}, "RAID 5", "degraded", HealthFailed},
		{nas.Array{Level: "raid6", State: "active", Action: "recover", Missing: 1}, "RAID 6", "rebuilding", HealthWarning},
		{nas.Array{Level: "raid1", State: "active", Action: "check"}, "RAID 1", "checking", HealthOK},
		{nas.Array{Level: "raid1", State: "inactive"}, "RAID 1", "inactive", HealthFailed},
		{nas.Array{Level: "zfs", State: "online", Action: "idle"}, "ZFS", "healthy", HealthOK},
		{nas.Array{Level: "zfs", State: "faulted", Action: "idle"}, "ZFS", "faulted", HealthFailed},
		{nas.Array{Level: "zfs raidz2", State: "degraded", Action: "recover"}, "ZFS RAID-Z2", "rebuilding", HealthWarning},
		{nas.Array{Level: "zfs mirror", State: "degraded"}, "ZFS mirror", "degraded", HealthFailed},
		{nas.Array{Level: "zfs draid", State: "online", Action: "check"}, "ZFS dRAID", "checking", HealthOK},
		{nas.Array{Level: "btrfs raid1", State: "active", Action: "idle"}, "Btrfs RAID 1", "healthy", HealthOK},
	}
	for _, test := range tests {
		if got := array(test.array); got.Level != test.level || got.State != test.state || got.Health != test.health {
			t.Errorf("%+v: got %s %s %s", test.array, got.Level, got.State, got.Health)
		}
	}
}

func TestContainer(t *testing.T) {
	entry := nas.Container{ID: "0123456789abcdef", Name: "media", State: "running", Status: "Up 2 days (unhealthy)", Ports: []int{6379, 8096, 9443}}
	got := container("192.0.2.20", entry, "jellyfin")
	want := []Link{{8096, "http://192.0.2.20:8096"}, {9443, "https://192.0.2.20:9443"}}
	if got.ID != "0123456789ab" || !got.Running || got.Health != HealthWarning || !slices.Equal(got.Links, want) {
		t.Errorf("got %+v", got)
	}
	if got := container("2001:db8::20", nas.Container{State: "exited", Ports: []int{80}}, ""); got.Health != HealthUnknown || got.Links[0].URL != "http://[2001:db8::20]:80" {
		t.Errorf("got %+v", got)
	}
}

func TestAppFromNAS(t *testing.T) {
	entry := nas.Container{
		State: "running", Version: "10.11", Update: "1.2.0", Ports: []int{30013, 30014},
		Pages: []string{"http://0.0.0.0:30013/web", "https://media.example", "javascript:alert(1)", "http://[::]/"},
	}
	got := container("192.0.2.20", entry, "")
	want := []Link{{30013, "http://192.0.2.20:30013/web"}, {443, "https://media.example"}, {80, "http://192.0.2.20:80/"}}
	if got.Version != "10.11" || got.Update == nil || got.Update.ID != "1.2.0" || !slices.Equal(got.Links, want) {
		t.Errorf("got %+v", got)
	}
}

func TestNASOnOneDisk(t *testing.T) {
	got := convert("192.0.2.20", nas.Report{FileSystems: []nas.FileSystem{{Name: "System", Used: 3, Size: 10}}}, nil)
	if got.Used != 3 || got.Capacity != 10 {
		t.Errorf("used %v of %v, want the system disk when there is nothing else", got.Used, got.Capacity)
	}
}

func TestNASCapacity(t *testing.T) {
	nas := convert("192.0.2.20", nas.Report{
		Product: "System Product Name", Board: "X470D4U",
		FileSystems: []nas.FileSystem{
			{Name: "System", Used: 1, Size: 10}, {Name: "a", Used: 20, Size: 100},
			{Name: "b", Used: 30, Size: 200}, {Name: "pool", Type: "mergerfs", Used: 50, Size: 300},
		},
	}, nil)
	if nas.Used != 50 || nas.Capacity != 300 || nas.Model != "X470D4U" || nas.FileSystems[0].Name != "pool" {
		t.Errorf("got %+v", nas)
	}
}

// single is a sample with one NAS.
func single(nas *NAS) Sample {
	return Sample{NAS: []NASServer{{NAS: *nas, kind: store.KindNAS}}}
}

func TestBackupServer(t *testing.T) {
	got := convert("192.0.2.30", nas.Report{
		Name: "vault",
		FileSystems: []nas.FileSystem{
			{Name: "System", Used: 1, Size: 10}, {Name: "main", Type: nas.TypeStore, Used: 60, Size: 100}, {Name: "photos", Type: nas.TypeSameDisk, Used: 60, Size: 100},
		},
		Backups: &nas.BackupState{Machines: 3, Count: 9, Failed: []string{"Verify of main"}, Missing: []string{"usb"}},
	}, nil)
	if got.Used != 60 || got.Capacity != 100 {
		t.Errorf("used %v of %v, want a shared disk only once", got.Used, got.Capacity)
	}
	items := attention(single(got), nil, DefaultRules, nil)
	if len(items) != 2 {
		t.Fatalf("attention = %+v", items)
	}
	for _, item := range items {
		if item.Page != "/storage/backups" || item.Level != HealthFailed {
			t.Errorf("item = %+v", item)
		}
	}
	if _, err := newNASWatcher(NASDevice{Kind: store.KindNAS}, nil, nil, slog.New(slog.DiscardHandler)).backups(t.Context()); !errors.Is(err, ErrNoBackups) {
		t.Errorf("backups of an ordinary NAS: %v", err)
	}
}

func TestNASProblem(t *testing.T) {
	watcher := newNASWatcher(NASDevice{Kind: store.KindNAS}, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if watcher.current() != nil {
		t.Fatal("nothing is connected yet")
	}
	watcher.latest = emptyNAS()
	watcher.receive(convert("192.0.2.20", nas.Report{Name: "nas"}, nil))
	watcher.fail(nas.ErrUnreachable)
	if watcher.current().Problem != nil {
		t.Error("one lost connection is not a problem yet")
	}
	watcher.fail(nas.ErrUnreachable)
	items := attention(single(watcher.current()), nil, DefaultRules, nil)
	if watcher.current().Name != "nas" || len(items) != 1 || items[0].Title != "The NAS does not respond" {
		t.Errorf("attention = %+v", items)
	}
	back := convert("192.0.2.20", nas.Report{Name: "nas", Log: []nas.LogLine{}}, nil)
	back.Crashed = true
	watcher.receive(back)
	if watcher.current().Problem != nil {
		t.Error("a new report has to clear the problem")
	}
	items = attention(single(watcher.current()), nil, DefaultRules, nil)
	if len(items) != 1 || items[0].Page != "/storage/logs" || items[0].Level != HealthWarning {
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
	changed := nas.customize(0, profiles)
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
	if list := attention(single(changed), nil, DefaultRules, nil); len(list) != 1 || !strings.HasSuffix(list[0].Title, ": Films") {
		t.Errorf("alerts: %+v", list)
	}
	if !nas.has(media) || !nas.has(desktop) || nas.has(store.NASItem{Kind: "lxc", Name: "desktop"}) || (*NAS)(nil).has(media) {
		t.Error("wrong answer to what is on the NAS")
	}
	if (*NAS)(nil).customize(0, profiles) != nil {
		t.Error("there is a NAS that does not exist")
	}
}

type fakeImages struct{ tracked []images.Image }

func (f *fakeImages) Track(_ string, list []images.Image) { f.tracked = list }

func (f *fakeImages) Version(image images.Image) string { return image.Version }

func (f *fakeImages) Find(image images.Image) *images.Update {
	return map[string]*images.Update{
		"app:latest": {ID: "new", Version: "1.3"}, "again:latest": {ID: "other", Version: "2.0", Rebuild: true}, "later:latest": {ID: "third", Pending: true},
	}[image.Name]
}

func TestAppUpdates(t *testing.T) {
	checker := &fakeImages{}
	watcher := newNASWatcher(NASDevice{Kind: store.KindNAS}, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	watcher.images = checker
	build := func(version string) *nas.Build {
		return &nas.Build{Digests: []string{"x"}, Architecture: "amd64", Created: 7, Labels: map[string]string{"org.opencontainers.image.version": version}}
	}
	report := nas.Report{Containers: []nas.Container{
		{Name: "again", Image: "again:latest", Build: build("2.0")}, {Name: "app", Image: "app:latest", Build: build("v1.2")}, {Name: "own", Image: "own"},
		{Name: "later", Image: "later:latest", Build: build("1")},
	}}
	report.Outdated = true
	nas := convert("192.0.2.9", report, nil)
	watcher.findUpdates(report, nas)
	if len(checker.tracked) != 3 || !nas.Outdated {
		t.Errorf("tracked %+v, outdated %v", checker.tracked, nas.Outdated)
	}
	profiles := &Profiles{}
	profiles.setNAS(store.NASItem{Kind: "container", Name: "app"}, store.Profile{Name: "My app"})
	want := []AppUpdate{{Key: "nas/app", ID: "new", App: "My app", From: "1.2", To: "1.3", Page: "/storage/container/app"}}
	if got := single(nas.customize(0, profiles)).AppUpdates(); !slices.Equal(got, want) {
		t.Errorf("updates = %+v", got)
	}
}

func TestDockerServers(t *testing.T) {
	report := nas.Report{
		Name: "crane", System: "Debian", Uptime: 60, Containers: []nas.Container{{Name: "web", Image: "app:latest", State: "running", Build: &nas.Build{Digests: []string{"x"}}}},
		Services: []nas.Service{{Name: "Docker", Enabled: true}}, FileSystems: []nas.FileSystem{{Name: "System", Used: 99, Size: 100}},
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	profiles := &Profiles{}
	profiles.setNAS(store.NASItem{Kind: "container", Name: "web"}, store.Profile{Name: "Of the NAS"})
	profiles.setNAS(store.NASItem{Server: 7, Kind: "container", Name: "web"}, store.Profile{Name: "Shop"})
	service := &Service{profiles: profiles, signs: store.Signs{NAS: map[int]string{7: "Crane"}}, control: Control{NAS: map[int]bool{7: true}}}
	for _, id := range []int{7, 2} {
		watcher := newNASWatcher(NASDevice{ID: id, Kind: store.KindDocker}, nil, &fakeImages{}, log)
		state := convert("192.0.2.30", report, nil)
		watcher.findUpdates(report, state)
		watcher.latest = state
		service.replaceNAS(id, watcher)
	}
	service.nas[0].fail(nas.ErrUnauthorized)
	service.nas[0].fail(nas.ErrUnauthorized)

	sample := Sample{NAS: service.customizeNAS(store.KindNAS), Dockers: service.customizeNAS(store.KindDocker)}
	if len(sample.NAS) != 0 || len(sample.Dockers) != 2 || sample.Dockers[0].ID != 2 || sample.Dockers[0].Sign != "" || sample.Dockers[0].Control {
		t.Fatalf("servers = %+v", sample.Dockers)
	}
	if server := sample.Dockers[1]; server.Sign != "Crane" || !server.Control || server.Containers[0].Title != "Shop" {
		t.Errorf("server = %+v", server)
	}
	want := []AppUpdate{
		{Key: "docker/2/web", ID: "new", App: "web", To: "1.3", Page: "/docker/2/container/web"},
		{Key: "docker/7/web", ID: "new", App: "Shop", To: "1.3", Page: "/docker/7/container/web"},
	}
	if got := sample.AppUpdates(); !slices.Equal(got, want) {
		t.Errorf("updates = %+v", got)
	}
	if got := answering(sample); got["docker/2"] || !got["docker/7"] {
		t.Errorf("answering = %v", got)
	}
	var found []string
	for _, item := range attention(sample, nil, DefaultRules, nil) {
		found = append(found, item.ID+" "+item.Host+" "+item.Page+" "+item.Title)
	}
	expected := []string{
		"docker/2 docker/2 /docker/2 The Docker server does not accept the key of MagiRack",
		"docker/7-files:System docker/7 /docker/7/disks Storage System is 99% full",
		"docker/7-services docker/7 /docker/7/system Service not running: Docker",
	}
	if !slices.Equal(found, expected) {
		t.Errorf("attention = %q", found)
	}
	if service.HasItem(store.NASItem{Server: 3, Kind: "container", Name: "web"}) || !service.HasItem(store.NASItem{Server: 7, Kind: "container", Name: "web"}) {
		t.Error("wrong answer to what is on the server")
	}
}

func TestSeveralNAS(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	service := &Service{profiles: &Profiles{}, signs: store.Signs{NAS: map[int]string{3: "Attic"}}, control: Control{NAS: map[int]bool{0: true}}}
	add := func(id int) {
		watcher := newNASWatcher(NASDevice{ID: id, Kind: store.KindNAS}, nil, nil, log)
		watcher.latest = convert("192.0.2.30", nas.Report{
			Name: "box", Uptime: 60, Log: []nas.LogLine{}, FileSystems: []nas.FileSystem{{Name: "data", Used: 99, Size: 100}},
		}, nil)
		service.replaceNAS(id, watcher)
	}
	found := func() (list []string) {
		sample := Sample{NAS: service.customizeNAS(store.KindNAS)}
		for _, item := range attention(sample, nil, DefaultRules, nil) {
			list = append(list, item.ID+" "+item.Host+" "+item.Page)
		}
		return list
	}
	// Findings about a single NAS are the same as when there could only be one.
	add(0)
	if got := found(); !slices.Equal(got, []string{"nas-files:data  /storage/disks"}) {
		t.Errorf("one: %q", got)
	}
	add(3)
	if got := found(); !slices.Equal(got, []string{"nas-files:data nas /storage/disks", "nas/3-files:data nas/3 /storage/3/disks"}) {
		t.Errorf("two: %q", got)
	}
	servers := service.customizeNAS(store.KindNAS)
	if servers[1].Sign != "Attic" || servers[1].Control || !servers[0].Control || servers[0].Sign != "" {
		t.Errorf("servers = %+v", servers)
	}
	if got := answering(Sample{NAS: servers}); !got["nas"] || !got["nas/3"] {
		t.Errorf("answering = %v", got)
	}
}
