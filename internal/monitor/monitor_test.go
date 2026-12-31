package monitor

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Mati-l33t/magirack/internal/proxmox"
)

const backupLog = `INFO: starting new backup job: vzdump 100 101 --mode snapshot --storage nas
INFO: Starting Backup of VM 100 (lxc)
INFO: Backup started at 2026-12-20 02:00:03
INFO: status = running
INFO: CT Name: dns
INFO: creating vzdump archive '/mnt/pve/nas/dump/vzdump-lxc-100-2026_12_20-02_00_03.tar.zst'
INFO: archive file size: 543MB
INFO: Finished Backup of VM 100 (00:01:30)
INFO: Backup finished at 2026-12-20 02:01:33
INFO: Starting Backup of VM 101 (qemu)
INFO: Backup started at 2026-12-20 02:01:33
INFO: status = running
ERROR: Backup of VM 101 failed - no space left on device
INFO: Failed at 2026-12-20 02:01:43
INFO: Starting Backup of VM 102 (lxc)
INFO: Backup started at 2026-12-20 02:01:43
INFO: Backup job finished with errors
TASK ERROR: job errors`

func TestBackupResults(t *testing.T) {
	results := backupResults("task", 1000, strings.Split(backupLog, "\n"))
	if len(results) != 2 {
		t.Fatalf("results = %+v, want only the two finished guests", results)
	}
	first, second := results[100], results[101]
	if !first.OK || first.Size != "543 MB" || first.StartedAt != 1000 || *first.Duration != 90 {
		t.Errorf("guest 100 = %+v", first)
	}
	if second.OK || second.Error != "no space left on device" || second.StartedAt != 1090 || *second.Duration != 10 {
		t.Errorf("guest 101 = %+v", second)
	}
}

func TestSplitBackupLogKeepsTheLinesOfOneGuest(t *testing.T) {
	lines := strings.Split(backupLog, "\n")
	sections := splitBackupLog(lines)
	section := lines[sections[1].from:sections[1].to]
	if !strings.Contains(section[0], "VM 101") || !strings.HasPrefix(section[len(section)-1], "INFO: Failed at") {
		t.Errorf("section = %q", section)
	}
}

func resource(uptime, in, out float64) proxmox.Resource {
	number := func(value float64) proxmox.Number { return proxmox.Number{Value: value, Valid: true} }
	return proxmox.Resource{VMID: 100, Uptime: number(uptime), NetworkIn: number(in), NetworkOut: number(out)}
}

func TestTrafficMeter(t *testing.T) {
	const unknown = -1
	value := func(rate *float64) float64 {
		if rate == nil {
			return unknown
		}
		return *rate
	}
	meter := trafficMeter{}
	steps := []struct {
		name           string
		resource       proxmox.Resource
		received, sent float64
	}{
		{"first reading", resource(100, 5e6, 5e6), unknown, unknown},
		{"ten seconds later", resource(110, 15e6, 10e6), 8, 4},
		{"counters unchanged", resource(110, 15e6, 10e6), 8, 4},
		{"after a restart", resource(3, 1e6, 1e6), unknown, unknown},
	}
	for _, step := range steps {
		measuredIn, measuredOut := meter.measure(step.resource)
		received, sent := value(measuredIn), value(measuredOut)
		if received != step.received || sent != step.sent {
			t.Errorf("%s: %v, %v, want %v, %v", step.name, received, sent, step.received, step.sent)
		}
	}
	meter.keep(map[int]bool{100: false})
	if len(meter) != 0 {
		t.Error("a stopped guest was not forgotten")
	}
}

func TestAttention(t *testing.T) {
	disk := 96.0
	host := Host{
		ID: "1.pve", Name: "pve",
		Storages: []Storage{
			{Name: "local", Online: true, Used: 50, Capacity: 100},
			{Name: "nas", Online: true, Used: 90, Capacity: 100},
			{Name: "usb", Online: false},
		},
		Pools:  []Pool{{Name: "rpool", Health: HealthOK}, {Name: "tank", State: "degraded", Health: HealthFailed}},
		Guests: []Guest{{ID: 104, Name: "git", DiskUsed: &disk, DiskTotal: 100}},
	}
	backups := &Backups{Guests: []GuestBackup{
		{Name: "a", Scheduled: true, Last: &BackupResult{OK: false}},
		{Name: "b"}, {Name: "c"}, {Name: "d"},
	}}
	var titles, pages []string
	for _, item := range attention(Sample{}, []hostState{{Host: host, backups: backups, failedServices: []string{"pveproxy"}}}, DefaultRules, nil) {
		titles, pages = append(titles, item.Title), append(pages, item.Page)
	}
	want := []string{
		"ZFS pool tank is degraded", "Service failed: pveproxy", "Storage usb is offline", "Last backup failed: a",
		"Storage nas is 90% full", "The disk of git is 96% full", "No backup job: b, c and 1 more",
	}
	if !slices.Equal(titles, want) {
		t.Errorf("titles = %q, want %q", titles, want)
	}
	if pages[0] != "/server/1.pve/storage" || pages[5] != "/server/1.pve/104" {
		t.Errorf("pages = %q", pages)
	}
	if items := attention(Sample{}, []hostState{{}}, DefaultRules, nil); items == nil || len(items) != 0 {
		t.Errorf("a healthy host lists %v", items)
	}
}

func TestAttentionOfSeveralServers(t *testing.T) {
	full := Storage{Name: "nas", Online: true, Used: 90, Capacity: 100, Shared: true}
	offline := Storage{Name: "nas", Shared: true}
	host := func(server int, name string, storage Storage) hostState {
		return hostState{Host: Host{ID: hostID(server, name), Name: name, server: server, Storages: []Storage{storage}}}
	}
	down, waiting := host(2, "down", offline), host(2, "waiting", offline)
	down.Problem, waiting.Problem = &Problem{Title: titleOffline}, &Problem{Title: titleConnecting}
	var titles []string
	states := []hostState{host(1, "a", full), host(1, "b", full), host(1, "c", offline), host(3, "d", full), down, waiting}
	for _, item := range attention(Sample{}, states, DefaultRules, nil) {
		titles = append(titles, item.Host+" "+item.Title)
	}
	want := []string{
		"1.c Storage nas is offline", "2.down The server is offline",
		"1.a Storage nas is 90% full", "3.d Storage nas is 90% full",
	}
	if !slices.Equal(titles, want) {
		t.Errorf("titles = %q, want %q", titles, want)
	}
}

func TestOwnMachine(t *testing.T) {
	state := func(uptime float64, self bool) hostState {
		return hostState{Host: Host{Uptime: uptime, Guests: []Guest{{Self: self}}}, readAt: time.Now()}
	}
	broken := state(1000, false)
	broken.Problem = &Problem{}
	tests := map[string]struct {
		states []hostState
		want   int
	}{
		"none":                      {nil, -1},
		"another uptime":            {[]hostState{state(500, false)}, -1},
		"the closest":               {[]hostState{state(1005, false), state(1001, false)}, 1},
		"the one that runs it":      {[]hostState{state(1000, false), state(1004, true), state(1000, false)}, 1},
		"an old answer":             {[]hostState{broken}, -1},
		"it runs on another server": {[]hostState{state(1000, false), state(500, true)}, -1},
	}
	for name, test := range tests {
		if got := ownMachine(test.states, 1000*time.Second); got != test.want {
			t.Errorf("%s: %d, want %d", name, got, test.want)
		}
	}
}

func TestReadBackupTask(t *testing.T) {
	number := func(value float64) proxmox.Number { return proxmox.Number{Value: value, Valid: true} }
	running := proxmox.Task{ID: "task", Subject: "101", StartedAt: number(1000)}
	waiting := []string{"INFO: trying to get global lock - waiting..."}
	if entry := readBackupTask(running, waiting); entry.ended || entry.saving != 101 || len(entry.results) != 0 {
		t.Errorf("running = %+v", entry)
	}
	machine := append(waiting,
		"INFO: Starting Backup of VM 101 (qemu)", "INFO: scsi0: dirty-bitmap status: created new",
		"INFO:   0% (164.0 MiB of 32.0 GiB) in 3s, read: 54.7 MiB/s, write: 51.2 MiB/s",
		"INFO:  42% (13.4 GiB of 32.0 GiB) in 1m 5s, read: 210.0 MiB/s, write: 180.3 MiB/s", "INFO: 90% is not a progress line")
	if entry := readBackupTask(running, machine); entry.startedAt != 1000 || entry.progress == nil || *entry.progress != 0.42 {
		t.Errorf("progress = %+v", entry)
	}
	container := append(waiting, "INFO: got global lock", "INFO: Starting Backup of VM 101 (lxc)")
	if entry := readBackupTask(running, container); entry.progress != nil || entry.waiting {
		t.Errorf("a container has no percentage: %+v", entry)
	}
	if entry := readBackupTask(running, waiting); !entry.waiting {
		t.Error("it waits for another backup")
	}
	job := proxmox.Task{ID: "task", StartedAt: number(1000)}
	if entry := readBackupTask(job, strings.Split(backupLog, "\n")); entry.saving != 0 || len(entry.results) != 2 {
		t.Errorf("job with several guests = %+v", entry)
	}

	failed := running
	failed.EndedAt, failed.Status = number(1002), "could not activate storage 'pbs'"
	entry := readBackupTask(failed, []string{"TASK ERROR: could not activate storage 'pbs'"})
	if result := entry.results[101]; !entry.ended || entry.saving != 0 || result.OK || result.Error != failed.Status || *result.Duration != 2 {
		t.Errorf("failed before it began = %+v", entry)
	}
	failed.Status = "OK"
	if entry := readBackupTask(failed, nil); len(entry.results) != 0 {
		t.Errorf("without a log = %+v", entry)
	}
}

func TestFollowBackup(t *testing.T) {
	watched := &Monitor{id: 1, order: []string{"pve"}, nodes: map[string]*node{"pve": {}}}
	host := Host{Name: "pve"}
	earlier := map[string]backupTask{"old": {ended: true, results: map[int]BackupResult{101: {OK: true}}}}
	watched.nodes["pve"].details.backupTasks = earlier
	if watched.Saving(101) || watched.expectsBackup(host) {
		t.Error("nothing runs yet")
	}
	took := 180.0
	earlier["older"] = backupTask{ended: true, results: map[int]BackupResult{101: {OK: true, StartedAt: 50, Duration: &took}, 100: {OK: true}}}
	earlier["failed"] = backupTask{ended: true, results: map[int]BackupResult{101: {StartedAt: 90, Duration: new(1.0)}}}
	watched.FollowBackup("pve", 101, "UPID:pve:1")
	watched.FollowBackup("gone", 102, "UPID:gone:1")
	if !watched.Saving(101) || watched.Saving(100) || watched.Saving(102) || len(earlier) != 3 {
		t.Errorf("tasks = %+v", watched.nodes["pve"].details.backupTasks)
	}
	if backup := watched.runningBackup(101); backup.TaskID != "UPID:pve:1" || backup.StartedAt == 0 || backup.Progress != nil || backup.Usual == nil || *backup.Usual != took {
		t.Errorf("running = %+v", backup)
	}
	if watched.expectsBackup(host) {
		t.Error("Proxmox needs a moment")
	}
	watched.nodes["pve"].details.backupsAt = time.Now().Add(-time.Second)
	if !watched.expectsBackup(host) || watched.expectsBackup(Host{Name: "gone"}) {
		t.Error("it is time to look")
	}
}
