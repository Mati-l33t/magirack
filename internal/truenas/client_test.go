package truenas

import (
	"context"
	"encoding/base64"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Mati-l33t/magirack/internal/certificate"
	"github.com/Mati-l33t/magirack/internal/nas"
	"github.com/Mati-l33t/magirack/internal/truenas/truenastest"
)

func connect(t *testing.T, server *truenastest.Server) *Client {
	t.Helper()
	client, err := New(Connection{URL: server.URL, User: truenastest.User, Key: truenastest.Key, Fingerprint: server.Fingerprint()})
	if err != nil {
		t.Fatal(err)
	}
	return client
}

// watch returns the first report that fits.
func watch(t *testing.T, client *Client, fits func(nas.Report) bool) nas.Report {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var found *nas.Report
	err := client.Watch(ctx, func(address string, report nas.Report) {
		if address != "127.0.0.1" {
			t.Errorf("address = %q", address)
		}
		if found == nil && fits(report) {
			found = &report
			cancel()
		}
	})
	if found == nil {
		t.Fatalf("no report fits: %v", err)
	}
	return *found
}

func find[T any](t *testing.T, list []T, name string, nameOf func(T) string) T {
	t.Helper()
	index := slices.IndexFunc(list, func(entry T) bool { return nameOf(entry) == name })
	if index < 0 {
		t.Fatalf("%s is missing in %+v", name, list)
	}
	return list[index]
}

func complete(report nas.Report) bool {
	return report.Updates != nil && len(report.Disks) > 0 && report.Disks[0].Temperature != nil && report.Containers[0].CPU != nil
}

func TestReport(t *testing.T) {
	t.Parallel()
	server := truenastest.Start(truenastest.Answers())
	defer server.Close()
	report := watch(t, connect(t, server), complete)

	if report.System != nas.TrueNAS || report.Name != "vault" || report.Version != "25.10.1" || report.Product != "X12STH-F" ||
		report.Boot != "" || report.Log == nil || report.Outdated || !report.Restart || *report.Updates != 1 || report.Uptime < 864000 {
		t.Errorf("system = %+v", report)
	}
	// The bridge has the same traffic once more, and the cache of ZFS is not in use.
	if *report.CPU != 0.125 || *report.Temperature != 48 || report.MemoryUsed != 8<<30 || *report.Received != 2.5e6 || *report.Sent != 1.25e6 {
		t.Errorf("load = %v %v %v %v %v", *report.CPU, *report.Temperature, report.MemoryUsed, *report.Received, *report.Sent)
	}
	services := []nas.Service{{Name: "SMB", Enabled: true, Running: true}, {Name: "NFS", Enabled: true}, {Name: "SSH"}, {Name: "futureservice", Enabled: true, Running: true}}
	if !slices.Equal(report.Services, services) {
		t.Errorf("services = %+v", report.Services)
	}
	if !strings.Contains(server.Params("pool.dataset.query"), `[["id","in",["tank","fast"]]]`) {
		t.Errorf("asked for %s", server.Params("pool.dataset.query"))
	}
}

func TestReportStorage(t *testing.T) {
	t.Parallel()
	server := truenastest.Start(truenastest.Answers())
	defer server.Close()
	report := watch(t, connect(t, server), complete)

	tank := find(t, report.Arrays, "tank", func(array nas.Array) string { return array.Name })
	members := []nas.Member{{Name: "sda"}, {Name: "sdb", Failed: true}, {Name: "sdc"}}
	if tank.Level != "zfs raidz1" || tank.State != "degraded" || tank.Action != "recover" || *tank.Progress != 0.425 || tank.Missing != 1 || !slices.Equal(tank.Members, members) {
		t.Errorf("tank = %+v", tank)
	}
	fast := find(t, report.Arrays, "fast", func(array nas.Array) string { return array.Name })
	if fast.Level != "zfs" || fast.State != "online" || fast.Action != "" || fast.Progress != nil {
		t.Errorf("fast = %+v", fast)
	}
	files := find(t, report.FileSystems, "tank", func(system nas.FileSystem) string { return system.Name })
	if files.Used != 8e12 || files.Size != 15.5e12 || report.FileSystems[0].Name != "System" {
		t.Errorf("file systems = %+v", report.FileSystems)
	}
	name := func(disk nas.Disk) string { return disk.Name }
	for disk, want := range map[string]struct {
		kind, trouble string
		passed        bool
	}{
		"sda": {"hdd", "", true}, "sdb": {"hdd", "ZFS found errors", false}, "sdc": {"hdd", "Uncorrected errors", false},
		"sdd": {"ssd", "", true}, "nvme0n1": {"nvme", "", true}, "sde": {"", "", false},
	} {
		if got := find(t, report.Disks, disk, name); got.Kind != want.kind || got.Trouble != want.trouble || (got.Passed != nil) != want.passed {
			t.Errorf("%s = %+v, want %+v", disk, got, want)
		}
	}
}

func TestReportApps(t *testing.T) {
	t.Parallel()
	server := truenastest.Start(truenastest.Answers())
	defer server.Close()
	report := watch(t, connect(t, server), complete)

	media := report.Containers[0]
	if media.Name != "jellyfin" || media.State != "running" || media.Image != "jellyfin/jellyfin:10.11.4" || media.Version != "10.11.4" || media.Update != "1.2.18" ||
		!slices.Equal(media.Ports, []int{30013}) || !slices.Equal(media.Pages, []string{"http://0.0.0.0:30013/web"}) || *media.CPU != 0.07 || *media.Memory != 700<<20 {
		t.Errorf("app = %+v", media)
	}
	if own, off := report.Containers[1], report.Containers[2]; own.State != "dead" || own.Update != "images" || own.CPU != nil || off.State != "exited" || off.Status != "Stopped" {
		t.Errorf("apps = %+v %+v", own, off)
	}
	want := []nas.Machine{
		{Name: "windows", Kind: nas.KindVM, State: "running", Cores: 4, MemoryTotal: 8 << 30}, {Name: "lab", Kind: nas.KindVM, State: "stopped", Cores: 1, MemoryTotal: 2 << 30},
	}
	if !slices.Equal(report.Machines, want) {
		t.Errorf("machines = %+v", report.Machines)
	}

	// Newer versions also have containers of their own.
	server.Set("container.query", `[{"id":1,"name":"dns","vcpus":null,"memory":null,"status":{"state":"SUSPENDED","pid":null}}]`)
	report = watch(t, connect(t, server), complete)
	if got := report.Machines[2]; got.Kind != nas.KindLXC || got.State != "paused" || got.Cores != 1 {
		t.Errorf("container = %+v", got)
	}
}

func TestMissingMethods(t *testing.T) {
	t.Parallel()
	answers := truenastest.Answers()
	server := truenastest.Start(map[string]string{"system.info": answers["system.info"], "reporting.realtime": `{"cpu":{"cpu":{"usage":null}},"memory":"odd"}`})
	defer server.Close()
	report := watch(t, connect(t, server), func(nas.Report) bool { return true })
	if report.Name != "vault" || report.CPU != nil || report.Received != nil || report.Updates != nil || len(report.Disks) != 0 {
		t.Errorf("report = %+v", report)
	}
}

func TestWatchRefuses(t *testing.T) {
	t.Parallel()
	server := truenastest.Start(truenastest.Answers())
	defer server.Close()
	other := truenastest.Start(nil)
	defer other.Close()
	mute := truenastest.Start(nil)
	defer mute.Close()
	old := httptest.NewTLSServer(http.NotFoundHandler())
	defer old.Close()
	plain := httptest.NewServer(truenastest.Handler(truenastest.Answers()))
	defer plain.Close()
	moved := httptest.NewTLSServer(http.RedirectHandler(plain.URL+apiPath, http.StatusFound))
	defer moved.Close()

	good := Connection{URL: server.URL, User: truenastest.User, Key: truenastest.Key, Fingerprint: server.Fingerprint()}
	at := func(url string, certificate string) Connection {
		changed := good
		changed.URL, changed.Fingerprint = url, certificate
		return changed
	}
	wrong := good
	wrong.Key = "2-other"
	stranger := strings.Repeat("AB:", 31) + "AB"
	for name, test := range map[string]struct {
		connection Connection
		want       error
	}{
		"another key":         {wrong, nas.ErrUnauthorized},
		"another certificate": {at(server.URL, stranger), nas.ErrIdentity},
		"unknown certificate": {at(server.URL, ""), nas.ErrUnreachable},
		"no server":           {at("https://127.0.0.1:1", server.Fingerprint()), nas.ErrUnreachable},
		"nothing to read":     {at(mute.URL, mute.Fingerprint()), nas.ErrReport},
		"too old":             {at(old.URL, certificate.Fingerprint(old.Certificate())), ErrOld},
		"without encryption":  {at(moved.URL, certificate.Fingerprint(moved.Certificate())), nas.ErrReport},
	} {
		client, err := New(test.connection)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		err = client.Watch(t.Context(), func(string, nas.Report) { t.Errorf("%s: got a report", name) })
		if !errors.Is(err, test.want) {
			t.Errorf("%s: error = %v, want %v", name, err, test.want)
		}
		if strings.Contains(err.Error(), test.connection.Key) {
			t.Errorf("%s: the error contains the key", name)
		}
	}
	if _, err := New(Connection{URL: plain.URL, User: "a", Key: "b"}); !errors.Is(err, ErrAddress) {
		t.Errorf("error = %v, want ErrAddress for an address without encryption", err)
	}
}

func TestWatchNoticesTheEnd(t *testing.T) {
	t.Parallel()
	server := truenastest.Start(truenastest.Answers())
	defer server.Close()
	client := connect(t, server)
	started := time.Now()
	err := client.Watch(t.Context(), func(string, nas.Report) { server.HangUp() })
	if !errors.Is(err, nas.ErrUnreachable) || time.Since(started) > 5*time.Second {
		t.Errorf("error = %v after %s", err, time.Since(started))
	}
}

func TestParseCode(t *testing.T) {
	t.Parallel()
	fingerprint := strings.Repeat("AB:", 31) + "AB"
	encode := func(text string) string { return base64.StdEncoding.EncodeToString([]byte(text)) }
	key := `{"id":3,"name":"magirack","username":"magirack","key":"3-secret"}`
	got, err := ParseCode(encode("192.0.2.20:8443|sha256 Fingerprint="+fingerprint+"|"+key) + "\n")
	if want := (Connection{"https://192.0.2.20:8443", "magirack", "3-secret", fingerprint}); err != nil || got != want {
		t.Errorf("got %+v, %v", got, err)
	}
	for name, code := range map[string]string{
		"nonsense":       "nonsense",
		"no key":         encode("192.0.2.20|sha256 Fingerprint=" + fingerprint + "|"),
		"no certificate": encode("192.0.2.20||" + key),
		"no address":     encode("|sha256 Fingerprint=" + fingerprint + "|" + key),
		"unencrypted":    encode("http://192.0.2.20|sha256 Fingerprint=" + fingerprint + "|" + key),
	} {
		if _, err := ParseCode(code); !errors.Is(err, ErrCode) {
			t.Errorf("%s: error = %v, want ErrCode", name, err)
		}
	}
}

func TestLevel(t *testing.T) {
	t.Parallel()
	for want, groups := range map[string][]vdev{
		"":       {{Type: "DISK"}},
		"stripe": {{Type: "DISK"}, {Type: "DISK"}},
		"mirror": {{Type: "MIRROR"}, {Type: "MIRROR"}},
		"raidz2": {{Type: "RAIDZ2"}},
	} {
		if got := level(groups); got != want {
			t.Errorf("level of %d %s = %q, want %q", len(groups), groups[0].Type, got, want)
		}
	}
	if got := level([]vdev{{Type: "MIRROR"}, {Type: "RAIDZ1"}}); got != "" {
		t.Errorf("mixed pool = %q, want no level", got)
	}
}

func TestReportCustomApp(t *testing.T) {
	t.Parallel()
	server := truenastest.Start(truenastest.Answers())
	defer server.Close()
	for image, want := range map[string]string{
		"docker.io/traefik/whoami:v1.10.0":             "1.10.0",
		"nginx:1.27@sha256:" + strings.Repeat("a", 64): "1.27",
		"nginx:latest": "",
		"nginx":        "",
	} {
		server.Set("app.query", `[{"id":"web","name":"web","state":"RUNNING","custom_app":true,"human_version":"1.0.0_custom",
			"metadata":{"app_version":"custom"},"active_workloads":{"container_details":[{"id":"c1","image":"`+image+`"}]}}]`)
		report := watch(t, connect(t, server), func(report nas.Report) bool { return len(report.Containers) == 1 })
		if got := report.Containers[0].Version; got != want {
			t.Errorf("version of %s = %q, want %q", image, got, want)
		}
	}
}

func TestReportInstances(t *testing.T) {
	t.Parallel()
	answers := truenastest.Answers()
	answers["container.query"] = ""
	answers["virt.instance.query"] = `[
		{"id":"dns","name":"dns","type":"CONTAINER","status":"RUNNING","cpu":"1","memory":268435456},
		{"id":"lab2","name":"lab2","type":"VM","status":"STOPPED","cpu":"0-2,5","memory":null}]`
	server := truenastest.Start(answers)
	defer server.Close()
	report := watch(t, connect(t, server), complete)
	name := func(machine nas.Machine) string { return machine.Name }
	if got, want := find(t, report.Machines, "dns", name), (nas.Machine{Name: "dns", Kind: nas.KindLXC, State: "running", Cores: 1, MemoryTotal: 256 << 20}); got != want {
		t.Errorf("container = %+v, want %+v", got, want)
	}
	if got := find(t, report.Machines, "lab2", name); got.Kind != nas.KindVM || got.State != "stopped" || got.Cores != 4 {
		t.Errorf("virtual machine = %+v", got)
	}
}

func TestChangesShowUpSoon(t *testing.T) {
	t.Parallel()
	server := truenastest.Start(truenastest.Answers())
	defer server.Close()
	started := time.Now()
	watch(t, connect(t, server), func(report nas.Report) bool {
		server.Set("app.query", `[{"id":"new","name":"new","state":"RUNNING"}]`)
		server.Set("vm.query", `[]`)
		server.Set("pool.query", `[{"name":"new","status":"DEGRADED","topology":{}}]`)
		return len(report.Containers) == 1 && report.Containers[0].Name == "new" && len(report.Arrays) == 2 && report.Arrays[1].Name == "new"
	})
	if passed := time.Since(started); passed > 5*time.Second {
		t.Errorf("a new app and a new pool showed up after %s", passed)
	}
}

func TestActivity(t *testing.T) {
	t.Parallel()
	answers := truenastest.Answers()
	answers["system.info"] = `{"version":"TrueNAS-25.10.1","hostname":"vault","boottime":{"$date":1798100000999}}`
	answers["alert.list"] = `[{"uuid":"u1","klass":"PoolStatus","args":{},"dismissed":false,"level":"CRITICAL","datetime":{"$date":1798167102500},
		"formatted":"Pool tank state is DEGRADED:<br>One or more devices &amp; more"}]`
	server := truenastest.Start(answers)
	defer server.Close()
	report := watch(t, connect(t, server), func(report nas.Report) bool { return len(report.Log) > 0 })
	want := []nas.LogLine{
		{Time: 1798167100_000000, Level: 6, Source: "admin", Text: "Signed in from 192.0.2.5 with a password"},
		{Time: 1798167101_000000, Level: 6, Source: "admin", Text: "App: Starting jellyfin"},
		{Time: 1798167165_000000, Level: 4, Source: "magirack", Text: "App: Stopping jellyfin (not allowed)"},
		{Time: 1798100000_000000, Level: 5, Source: "TrueNAS", Text: "System started"},
		{Time: 1798167102_500000, Level: 2, Source: "TrueNAS", Text: "Pool tank state is DEGRADED: One or more devices & more"},
	}
	if !slices.Equal(report.Log, want) {
		t.Errorf("log = %+v\nwant  %+v", report.Log, want)
	}
}

func TestActivityOnce(t *testing.T) {
	t.Parallel()
	first := action{ID: "1", Time: 100, User: "admin", Event: "REBOOT", Success: true}
	first.Data.Reason = "Update"
	second := action{ID: "2", Time: 100, Address: "192.0.2.9", User: ".UNAUTHENTICATED", Event: "AUTHENTICATION"}
	second.Data.Credentials.Data.User, second.Data.Error = "root", "Bad username or password"
	service := action{ID: "4", Time: 101, User: "admin", Event: "METHOD_CALL", Success: true}
	service.Data.Method, service.Data.Description, service.Data.Authorized, service.Data.Params = "service.control", "Service Control: ", true, []any{"START", "ssh", nil}
	own := action{ID: "3", Time: 101, User: "reader", Event: "AUTHENTICATION", Success: true}
	own.Data.Credentials.Kind = "API_KEY"

	log := activity{reader: "reader"}
	if log.take() != nil {
		t.Error("there is a log before the first answer")
	}
	log.add([]action{first})
	log.add([]action{first, second, own, service})
	want := []nas.LogLine{
		{Time: 100_000000, Level: 5, Source: "TrueNAS", Text: "System is rebooting: Update"},
		{Time: 100_000000, Level: 4, Source: "TrueNAS", Text: `Sign-in as "root" from 192.0.2.9 failed: Bad username or password`},
		{Time: 101_000000, Level: 6, Source: "admin", Text: "Start service ssh"},
	}
	if got := log.take(); !slices.Equal(got, want) {
		t.Errorf("log = %+v\nwant  %+v", got, want)
	}
	if got := log.take(); got == nil || len(got) != 0 {
		t.Errorf("the lines came again: %+v", got)
	}
}

func TestReportWithoutActivity(t *testing.T) {
	t.Parallel()
	answers := truenastest.Answers()
	answers["audit.query"] = ""
	server := truenastest.Start(answers)
	defer server.Close()
	if report := watch(t, connect(t, server), complete); report.Log != nil {
		t.Errorf("log = %v, want none", report.Log)
	}
}

func TestAppLog(t *testing.T) {
	t.Parallel()
	server := truenastest.Start(truenastest.Answers())
	defer server.Close()
	client := connect(t, server)
	if _, err := client.AppLog(t.Context(), "jellyfin"); !errors.Is(err, nas.ErrUnreachable) {
		t.Errorf("error = %v without a connection", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ready := make(chan struct{})
	var once sync.Once
	var background sync.WaitGroup
	defer background.Wait()
	defer cancel()
	background.Go(func() { client.Watch(ctx, func(string, nas.Report) { once.Do(func() { close(ready) }) }) })
	<-ready
	// The second time shows the same lines, although the container ended.
	for range 2 {
		lines, err := client.AppLog(ctx, "jellyfin")
		if err != nil || len(lines) == 0 {
			t.Fatalf("got %v, %v", lines, err)
		}
		texts := map[string]int{}
		for _, line := range lines {
			texts[line.Text] = line.Level
		}
		if want := map[string]int{"Starting up": 6, `level=error msg="no database"`: 3}; !maps.Equal(texts, want) {
			t.Errorf("lines = %v, want %v", texts, want)
		}
		if !slices.IsSortedFunc(lines, func(a, b nas.LogLine) int { return int(a.Time - b.Time) }) {
			t.Errorf("lines are out of order: %+v", lines)
		}
	}
	if lines, err := client.AppLog(ctx, "unknown"); err != nil || len(lines) != 0 {
		t.Errorf("unknown app: %v, %v", lines, err)
	}
}

func TestLevelOf(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]int{
		"GET /errors 200": 6, "[ERROR] disk": 3, "[error] disk": 3, `{"level":"warn","msg":"x"}`: 4, "2026 WARN x": 4,
		"level=info no error": 6, "FATAL: no": 3, "[warning] x": 4,
	} {
		if got := levelOf(text); got != want {
			t.Errorf("level of %q = %d, want %d", text, got, want)
		}
	}
}
