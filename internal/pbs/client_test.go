package pbs

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Mati-l33t/magirack/internal/nas"
	"github.com/Mati-l33t/magirack/internal/pbs/pbstest"
)

func connect(t *testing.T, server *pbstest.Server) *Client {
	t.Helper()
	connection, err := ParseCode(server.Code())
	if err != nil {
		t.Fatal(err)
	}
	client, err := New(connection)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

// firstReport ends the connection after one report.
func firstReport(t *testing.T, client *Client) (nas.Report, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	var first *nas.Report
	err := client.Watch(ctx, func(address string, report nas.Report) {
		if address != "127.0.0.1" {
			t.Errorf("address = %q", address)
		}
		first = &report
		cancel()
	})
	if first == nil {
		return nas.Report{}, err
	}
	return *first, nil
}

func TestReport(t *testing.T) {
	server := pbstest.Start()
	defer server.Close()
	report, err := firstReport(t, connect(t, server))
	if err != nil {
		t.Fatal(err)
	}
	if report.Name != "vault" || report.Version != "4.2.16" || report.Processor != "2 × Xeon" || *report.CPU != 0.25 || *report.Updates != 2 || *report.Received != 1000 {
		t.Errorf("report = %+v", report)
	}
	wantSystems := []nas.FileSystem{
		{ID: "/", Name: "System", Used: 8192, Size: 25300692992},
		{ID: "store:main", Name: "main", Type: nas.TypeStore, Used: 600, Size: 1000},
		{ID: "store:offsite", Name: "offsite", Type: nas.TypeStore, Used: 500, Size: 2000},
	}
	if !reflect.DeepEqual(report.FileSystems, wantSystems) {
		t.Errorf("file systems = %+v", report.FileSystems)
	}
	wantServices := []nas.Service{{Name: "proxmox-backup", Enabled: true, Running: true}, {Name: "postfix", Enabled: true}, {Name: "syslog", Running: true}}
	if !reflect.DeepEqual(report.Services, wantServices) {
		t.Errorf("services = %+v", report.Services)
	}
	if disk := report.Disks[0]; disk.Name != "sda" || !*disk.Passed || disk.Kind != "hdd" {
		t.Errorf("disk = %+v", disk)
	}
	// The cleanup succeeded after its failure, and the copy failed long ago.
	backups := report.Backups
	if backups.Machines != 3 || backups.Count != 5 || !reflect.DeepEqual(backups.Failed, []string{"Verify of main"}) || len(backups.Missing) != 0 {
		t.Errorf("backups = %+v", backups)
	}
	if age := time.Since(time.Unix(*backups.Newest, 0)); age < 59*time.Minute || age > 61*time.Minute {
		t.Errorf("the newest backup is %v old", age)
	}
}

func TestReportWithoutParts(t *testing.T) {
	server := pbstest.Start()
	defer server.Close()
	for _, path := range []string{"nodes/localhost/disks/list", "nodes/localhost/services", "nodes/localhost/apt/update", "nodes/localhost/rrd", "nodes/localhost/tasks", "admin/datastore/main/namespace"} {
		server.Set(path, "")
	}
	server.Set("status/datastore-usage", `[{"store":"main","error":"unable to open chunk store"},{"store":"a","total":100,"avail":40,"used":60},{"store":"b","total":100,"avail":40,"used":60},{"store":"usb","mount-status":"notmounted"}]`)
	report, err := firstReport(t, connect(t, server))
	if err != nil {
		t.Fatal(err)
	}
	if report.Name != "pbs" || report.Updates != nil || report.Received != nil || !reflect.DeepEqual(report.Backups.Missing, []string{"main"}) {
		t.Errorf("report = %+v, backups %+v", report, report.Backups)
	}
	if systems := report.FileSystems; len(systems) != 3 || systems[1].Type != nas.TypeStore || systems[2].Type != nas.TypeSameDisk {
		t.Errorf("file systems = %+v, want the second store on the disk of the first", systems)
	}
}

func TestBackups(t *testing.T) {
	server := pbstest.Start()
	defer server.Close()
	client := connect(t, server)
	list, err := client.Backups(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if store := list.Stores[0]; store.Name != "main" || store.Note != "The big one" || *store.Saved != 12.5 || store.FullAt == nil {
		t.Errorf("store = %+v", store)
	}
	if store := list.Stores[1]; store.Saved != nil || store.FullAt != nil {
		t.Errorf("store = %+v", store)
	}
	var groups []nas.BackupGroup
	for _, group := range list.Groups {
		group.Newest, group.Size = 0, 0
		groups = append(groups, group)
	}
	want := []nas.BackupGroup{
		{Store: "main", Kind: nas.KindVM, ID: "99", Count: 1, Verified: 1, Broken: 1},
		{Store: "main", Kind: nas.KindLXC, ID: "101", Note: "photos", Count: 2, Verified: 1},
		{Store: "main", Namespace: "office", Kind: nas.KindHost, ID: "desk", Count: 1},
	}
	if !reflect.DeepEqual(groups, want) {
		t.Errorf("groups = %+v", groups)
	}
	var jobs [][3]string
	for _, job := range list.Jobs {
		jobs = append(jobs, [3]string{job.Label, job.Subject, job.Status})
	}
	wantJobs := [][3]string{
		{"Backup", "LXC 101 in main", nas.JobRunning},
		{"Verify", "main", nas.JobFailed},
		{"Garbage collection", "main", nas.JobOK},
		{"Prune", "offsite", nas.JobWarning},
		{"Backup", "desk in main", nas.JobOK},
		{"Garbage collection", "main", nas.JobFailed},
		{"Sync", "main", nas.JobFailed},
	}
	if !reflect.DeepEqual(jobs, wantJobs) {
		t.Errorf("jobs = %v", jobs)
	}
	if job := list.Jobs[1]; *job.Duration != 90 || job.Message != "verification failed - please check the log for details" || list.Jobs[0].Duration != nil {
		t.Errorf("job = %+v", job)
	}
}

func TestBackupsOfBrokenStore(t *testing.T) {
	server := pbstest.Start()
	defer server.Close()
	client := connect(t, server)
	server.Set("admin/datastore/main/snapshots?ns=office", "")
	list, err := client.Backups(t.Context())
	if err != nil || len(list.Stores) != 2 || len(list.Groups) != 0 || list.Stores[0].Problem == "" || list.Stores[1].Problem != "" {
		t.Fatalf("list = %+v, %v", list, err)
	}
	// The next page gets the same list, without another request.
	server.Close()
	if again, err := client.Backups(t.Context()); err != nil || len(again.Stores) != 2 {
		t.Errorf("second list = %+v, %v", again, err)
	}
	client.listedAt = time.Now().Add(-listKept)
	if _, err := client.Backups(t.Context()); !errors.Is(err, nas.ErrUnreachable) {
		t.Errorf("after a while: %v", err)
	}
}

func TestRefusals(t *testing.T) {
	server := pbstest.Start()
	defer server.Close()
	connection, err := ParseCode(server.Code())
	if err != nil {
		t.Fatal(err)
	}
	try := func(change func(*Connection)) error {
		changed := connection
		change(&changed)
		client, err := New(changed)
		if err != nil {
			t.Fatal(err)
		}
		_, err = firstReport(t, client)
		return err
	}
	if err := try(func(c *Connection) { c.Secret = "wrong" }); !errors.Is(err, nas.ErrUnauthorized) {
		t.Errorf("with a wrong secret: %v", err)
	}
	refused := server.Refused()
	if err := try(func(c *Connection) { c.Fingerprint = "00" + c.Fingerprint[2:] }); !errors.Is(err, nas.ErrIdentity) {
		t.Errorf("with another certificate: %v", err)
	}
	if err := try(func(c *Connection) { c.Fingerprint = "" }); !errors.Is(err, nas.ErrUnreachable) {
		t.Errorf("with a certificate that nobody has signed: %v", err)
	}
	if server.Refused() != refused {
		t.Error("the token was sent to a server with another certificate")
	}
	server.Set("nodes/localhost/status", "")
	if err := try(func(*Connection) {}); !errors.Is(err, nas.ErrReport) {
		t.Errorf("without the role: %v", err)
	}
	server.Close()
	if err := try(func(*Connection) {}); !errors.Is(err, nas.ErrUnreachable) {
		t.Errorf("without a server: %v", err)
	}
}

func TestParseCode(t *testing.T) {
	const print = "46:f6:21:b3:fd:d1:dc:13:11:c4:dd:23:d9:24:4e:d3:64:99:df:eb:f2:51:db:a4:36:4c:95:d6:7d:83:2c:f9"
	code := func(text string) string { return base64.StdEncoding.EncodeToString([]byte(text)) }
	connection, err := ParseCode(code("192.0.2.30:8007|" + print + "|Result: {\"tokenid\": \"magirack@pbs!rack\", \"value\": \"10f4\"}\n"))
	if err != nil || connection.URL != "https://192.0.2.30:8007" || connection.TokenID != "magirack@pbs!rack" || connection.Secret != "10f4" {
		t.Errorf("got %+v, %v", connection, err)
	}
	for _, bad := range []string{
		"nonsense", code("a|b"), code("192.0.2.30|" + print + "|"), code("192.0.2.30|46:f6|{}"), code("http://192.0.2.30|" + print + `|{"tokenid":"a@pbs!b","value":"c"}`),
		code("192.0.2.30|" + print + `|{"tokenid":"a@pbs","value":"c"}`), code("192.0.2.30|" + print + `|{"tokenid":"a@pbs!b","value":"c:d"}`),
	} {
		if _, err := ParseCode(bad); !errors.Is(err, ErrCode) {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

func TestTooManyBackups(t *testing.T) {
	server := pbstest.Start()
	defer server.Close()
	client := connect(t, server)
	var many strings.Builder
	for id := range mostGroups + 1 {
		fmt.Fprintf(&many, `,{"backup-type":"vm","backup-id":"%d","backup-time":1}`, id)
	}
	server.Set("admin/datastore/main/snapshots", "["+many.String()[1:]+"]")
	server.Set("admin/datastore/main/groups", "["+many.String()[1:]+"]")
	list, err := client.Backups(t.Context())
	if err != nil || len(list.Groups) != 0 || list.Stores[0].Problem == "" || list.Stores[1].Problem != "" {
		t.Errorf("%d groups, stores %+v, %v", len(list.Groups), list.Stores, err)
	}
	report, err := firstReport(t, client)
	if err != nil || report.Backups.Machines != 1 {
		t.Errorf("backups = %+v, %v", report.Backups, err)
	}
	if note := firstLine(strings.Repeat("ö", 5000) + "\nmore"); note != strings.Repeat("ö", mostText)+"…" {
		t.Errorf("a long note has %d bytes", len(note))
	}
}
