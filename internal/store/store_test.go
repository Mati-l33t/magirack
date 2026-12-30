package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/Mati-l33t/magirack/internal/linuxnas"
	"github.com/Mati-l33t/magirack/internal/proxmox"
	"github.com/Mati-l33t/magirack/internal/truenas"
)

func open(t *testing.T, directory string) *Store {
	t.Helper()
	database, err := Open(directory)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	return database
}

// earlier creates a database as it was when there could only be one Proxmox server.
func earlier(t *testing.T, content string) string {
	t.Helper()
	directory := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(directory, "magirack.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, statement := range []string{migrations[0], migrations[1], "PRAGMA user_version = 2", content} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	return directory
}

func TestMigrationKeepsTheServer(t *testing.T) {
	database := open(t, earlier(t, `
		INSERT INTO settings VALUES
			('proxmox', '{"url":"https://192.0.2.10:8006","tokenId":"magirack@pve!monitor","secret":"a","fingerprint":"AB"}'),
			('proxmox-control', '{"id":"magirack-control@pve!power","secret":"b"}'),
			('signs', '{"server":"Atlas","nas":"Vault","firewall":"","switch":""}'),
			('pfsense', '{}');
		INSERT INTO guest_profiles VALUES (104, '{"name":"Wiki","apps":[{"name":"Wiki","url":"http://192.0.2.4","icon":"wiki"}]}');`))

	servers, err := database.ProxmoxServers()
	if err != nil {
		t.Fatal(err)
	}
	want := []ProxmoxServer{{
		ID:         1,
		Connection: &proxmox.Connection{URL: "https://192.0.2.10:8006", TokenID: "magirack@pve!monitor", Secret: "a", Fingerprint: "AB"},
		Members:    []proxmox.Member{},
		Power:      &proxmox.Token{ID: "magirack-control@pve!power", Secret: "b"},
	}}
	if !reflect.DeepEqual(servers, want) {
		t.Errorf("servers = %+v", servers)
	}
	profiles, err := database.Profiles()
	if err != nil || len(profiles) != 1 || profiles[GuestKey{1, 104}].Name != "Wiki" || len(profiles[GuestKey{1, 104}].Apps) != 1 {
		t.Errorf("profiles = %+v, %v", profiles, err)
	}
	signs, err := database.Signs()
	if err != nil || !reflect.DeepEqual(signs, Signs{Servers: map[string]string{"1": "Atlas"}, NAS: map[int]string{0: "Vault"}}) {
		t.Errorf("signs = %+v, %v", signs, err)
	}
	for setting, want := range map[string]bool{"proxmox": false, "proxmox-control": false, "pfsense": true} {
		if found, err := database.Setting(setting, &struct{}{}); err != nil || found != want {
			t.Errorf("setting %s: %v, %v", setting, found, err)
		}
	}
}

func TestMigrationOfAnEmptyDatabase(t *testing.T) {
	database := open(t, earlier(t, ""))
	if servers, err := database.ProxmoxServers(); err != nil || len(servers) != 0 {
		t.Errorf("servers = %+v, %v", servers, err)
	}
}

func TestProxmoxServers(t *testing.T) {
	database := open(t, t.TempDir())
	connection := &proxmox.Connection{URL: "https://192.0.2.10:8006"}
	first, err := database.SaveProxmoxServer(ProxmoxServer{Identity: "one", Connection: connection})
	if err != nil {
		t.Fatal(err)
	}
	second, err := database.SaveProxmoxServer(ProxmoxServer{Identity: "two", Connection: connection})
	if err != nil || first != 1 || second != 2 {
		t.Fatalf("IDs = %d, %d, %v", first, second, err)
	}
	token := &proxmox.Token{ID: "a@pve!b", Secret: "c"}
	backups := &proxmox.BackupKey{Token: *token, Storage: "vault"}
	members := []proxmox.Member{{Name: "pve1", Address: "192.0.2.10"}}
	for _, err := range []error{
		database.SaveProxmoxPower(1, token), database.SaveProxmoxBackups(1, backups), database.SaveProxmoxConsoles(2, token), database.SaveProxmoxBackups(2, backups), database.SaveProxmoxMembers(1, "uno", members),
		database.SaveProfile(GuestKey{1, 100}, Profile{Name: "a"}), database.SaveProfile(GuestKey{2, 100}, Profile{Name: "b"}),
		database.DisconnectProxmox(2),
		// A late answer of a server that is gone changes nothing.
		database.SaveProxmoxMembers(2, "late", members),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	servers, err := database.ProxmoxServers()
	want := []ProxmoxServer{
		{ID: 1, Identity: "uno", Connection: connection, Members: members, Power: token, Backups: backups},
		{ID: 2, Identity: "two", Members: []proxmox.Member{}},
	}
	if err != nil || !reflect.DeepEqual(servers, want) {
		t.Errorf("servers = %+v, %v", servers, err)
	}
	profiles, err := database.Profiles()
	if err != nil || profiles[GuestKey{1, 100}].Name != "a" || profiles[GuestKey{2, 100}].Name != "b" {
		t.Errorf("profiles = %+v, %v", profiles, err)
	}
}

func TestNASProfiles(t *testing.T) {
	database, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	item := NASItem{Kind: "container", Name: "media"}
	profile := Profile{Name: "Films", Icon: "own", Apps: []App{{Name: "Films", URL: "https://films.example.org", Icon: "linked"}}}
	elsewhere, another := NASItem{Server: 1, Kind: "container", Name: "media"}, Profile{Name: "Series"}
	if err := errors.Join(database.SaveNASProfile(item, profile), database.SaveNASProfile(elsewhere, another)); err != nil {
		t.Fatal(err)
	}
	profiles, err := database.NASProfiles()
	if err != nil || !reflect.DeepEqual(profiles, map[NASItem]Profile{item: profile, elsewhere: another}) {
		t.Errorf("got %+v, %v", profiles, err)
	}
	sites := map[string]any{"sites": []map[string]any{{"id": 1, "icon": "chosen"}, {"id": 2, "siteIcon": "found"}, {"id": 3, "name": "unused"}}}
	if err := database.SaveSetting(WebsitesSetting, sites); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"own", "linked", "chosen", "found", "unused"} {
		if err := database.SaveIcon(id, Icon{MediaType: "image/png", Content: []byte{1}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := database.DeleteUnusedIcons(-time.Hour); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]bool{"own": true, "linked": true, "chosen": true, "found": true, "unused": false} {
		if icon, err := database.Icon(id); err != nil || (icon != nil) != want {
			t.Errorf("icon %s: %v, %v", id, icon, err)
		}
	}
	if err := database.SaveNASProfile(item, Profile{}); err != nil {
		t.Fatal(err)
	}
	if profiles, err := database.NASProfiles(); err != nil || len(profiles) != 1 {
		t.Errorf("after the reset: %+v, %v", profiles, err)
	}
}

// before creates a database as it was after some of the migrations.
func before(t *testing.T, version int, content string) string {
	t.Helper()
	directory := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(directory, "magirack.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, statement := range append(slices.Clone(migrations[:version]), fmt.Sprintf("PRAGMA user_version = %d", version), content) {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	return directory
}

// oneNAS is the version of the database that knew only one NAS.
const oneNAS = 10

func TestMigrationKeepsTheNAS(t *testing.T) {
	const others = `
		INSERT INTO docker_servers VALUES
			(1, 'a', '{"addresses":["192.0.2.7:22"],"hostKey":"a"}', 'crane-control', 1),
			(2, 'b', '{"addresses":["192.0.2.8:22"],"hostKey":"b"}', '', 0),
			(3, 'n', NULL, '', 0);
		INSERT INTO nas_log VALUES (5, 'kernel', 'started', 6, 1);
		INSERT INTO nas_stops (stopped_at, back_at, clean) VALUES (1, 2, 0);
		INSERT INTO nas_profiles VALUES (0, 'container', 'web', '{"name":"Shop","apps":[]}');
		INSERT INTO settings VALUES ('nas-boot', '{"boot":"x"}'), ('openmediavault-key', '"reading"'),
			('signs', '{"servers":null,"dockers":{"2":"Barge"},"nas":"Vault","firewall":"Wall","switch":"","ups":""}');`
	docker := []NASServer{
		{ID: 1, Kind: KindDocker, Connection: NASConnection{Program: &linuxnas.Connection{Addresses: []string{"192.0.2.7:22"}, HostKey: "a"}}, Control: NASControl{Allowed: true, Key: "crane-control"}},
		{ID: 2, Kind: KindDocker, Connection: NASConnection{Program: &linuxnas.Connection{Addresses: []string{"192.0.2.8:22"}, HostKey: "b"}}},
	}
	program := NASConnection{Program: &linuxnas.Connection{Addresses: []string{"192.0.2.9:22"}, HostKey: "n"}}
	api := NASConnection{TrueNAS: &truenas.Connection{URL: "https://192.0.2.5:443", User: "magirack", Key: "1-a", Fingerprint: "AB"}}
	const (
		programSetting = `INSERT INTO settings VALUES ('openmediavault', '{"addresses":["192.0.2.9:22"],"hostKey":"n"}');`
		apiSetting     = `INSERT INTO settings VALUES ('truenas', '{"url":"https://192.0.2.5:443","user":"magirack","key":"1-a","fingerprint":"AB"}');`
	)
	tests := map[string]struct {
		settings string
		want     []NASServer
	}{
		"none":        {"", nil},
		"only read":   {programSetting, []NASServer{{Kind: KindNAS, Connection: program}}},
		"key made":    {programSetting + `INSERT INTO settings VALUES ('openmediavault-control-key', '"k\n1"');`, []NASServer{{Kind: KindNAS, Connection: program, Control: NASControl{Key: "k\n1"}}}},
		"control":     {programSetting + `INSERT INTO settings VALUES ('openmediavault-control-key', '"k"'), ('openmediavault-control', 'true');`, []NASServer{{Kind: KindNAS, Connection: program, Control: NASControl{Allowed: true, Key: "k"}}}},
		"TrueNAS":     {apiSetting, []NASServer{{Kind: KindNAS, Connection: api}}},
		"its control": {apiSetting + `INSERT INTO settings VALUES ('truenas-control', '{"user":"c","key":"2-b"}');`, []NASServer{{Kind: KindNAS, Connection: api, Control: NASControl{Allowed: true, TrueNAS: &truenas.Key{User: "c", Key: "2-b"}}}}},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			database := open(t, before(t, oneNAS, others+test.settings))
			if servers, err := database.NASServers(); err != nil || !reflect.DeepEqual(servers, append(test.want, docker...)) {
				t.Errorf("servers = %+v, %v", servers, err)
			}
			if signs, err := database.Signs(); err != nil || !reflect.DeepEqual(signs, Signs{NAS: map[int]string{0: "Vault", 2: "Barge"}, Firewall: "Wall"}) {
				t.Errorf("signs = %+v, %v", signs, err)
			}
			lines, err := database.Log(0, LogQuery{Before: 10, Level: 7, Limit: 10})
			if err != nil || len(lines) != 1 || lines[0].Text != "started" {
				t.Errorf("log = %+v, %v", lines, err)
			}
			if stops, err := database.Stops(0, 10); err != nil || len(stops) != 1 {
				t.Errorf("stops = %+v, %v", stops, err)
			}
			if profiles, err := database.NASProfiles(); err != nil || profiles[NASItem{Kind: "container", Name: "web"}].Name != "Shop" {
				t.Errorf("profiles = %+v, %v", profiles, err)
			}
			for setting, want := range map[string]bool{"nas-boot/0": true, "nas-key": true, "nas-boot": false, "openmediavault": false, "openmediavault-key": false, "openmediavault-control-key": false, "truenas": false, "truenas-control": false} {
				var value any
				if found, err := database.Setting(setting, &value); err != nil || found != want {
					t.Errorf("setting %s: %v, %v", setting, found, err)
				}
			}
		})
	}
}

func TestNASServers(t *testing.T) {
	database := open(t, t.TempDir())
	at := func(address, hostKey string) NASConnection {
		return NASConnection{Program: &linuxnas.Connection{Addresses: []string{address}, HostKey: hostKey}}
	}
	api := NASConnection{TrueNAS: &truenas.Connection{URL: "https://192.0.2.5:443", User: "u", Key: "k"}}
	connect := func(kind NASKind, connection NASConnection, want int) {
		t.Helper()
		if id, err := database.ConnectNAS(kind, connection); err != nil || id != want {
			t.Errorf("number = %d (%v), want %d", id, err, want)
		}
	}
	first, second := at("192.0.2.7:22", "a"), at("192.0.2.8:22", "b")
	// The first NAS gets the number that a single one always had.
	connect(KindDocker, first, 1)
	connect(KindNAS, second, 0)
	connect(KindNAS, api, 2)
	allowed, prepared := NASControl{Allowed: true, Key: "one"}, NASControl{Key: "two"}
	if err := errors.Join(database.SaveNASControl(1, allowed), database.SaveNASControl(0, prepared), database.DisconnectNAS(1)); err != nil {
		t.Fatal(err)
	}
	// Nothing may be allowed on a server that is gone.
	if err := database.SaveNASControl(1, allowed); err != nil {
		t.Fatal(err)
	}
	expect := func(want ...NASServer) {
		t.Helper()
		if servers, err := database.NASServers(); err != nil || !reflect.DeepEqual(servers, want) {
			t.Errorf("servers = %+v, %v, want %+v", servers, err, want)
		}
	}
	nas, box := NASServer{ID: 0, Kind: KindNAS, Connection: second, Control: prepared}, NASServer{ID: 2, Kind: KindNAS, Connection: api}
	expect(nas, box)
	moved := at("192.0.2.9:22", "a")
	connect(KindDocker, moved, 1)
	expect(nas, NASServer{ID: 1, Kind: KindDocker, Connection: moved}, box)
	// The same server can come back as the other kind, and has other names there.
	connect(KindNAS, first, 3)

	elsewhere := NASConnection{TrueNAS: &truenas.Connection{URL: "https://192.0.2.6:443", User: "u", Key: "k"}}
	if err := errors.Join(database.DisconnectNAS(1), database.DisconnectNAS(3), database.MoveNAS(2, elsewhere), database.MoveNAS(3, api)); err != nil {
		t.Fatal(err)
	}
	box.Connection = elsewhere
	expect(nas, box)
	// An address that a server had before is free again.
	connect(KindNAS, api, 4)
	if err := errors.Join(database.DisconnectNAS(4), database.MoveNAS(2, api)); err != nil {
		t.Fatal(err)
	}
	box.Connection = api
	expect(nas, box)
}

func TestLogsStayApart(t *testing.T) {
	database := open(t, t.TempDir())
	line := []LogLine{{Time: 5, Level: 6, Source: "kernel", Text: "started"}}
	for server := range 2 {
		if err := errors.Join(database.SaveLog(server, line), database.SaveStop(server, Stop{BackAt: 5})); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(database.CleanLog(2, 100, 100, 0), database.DeleteStops(2, 100), database.KeepLog(1, 0, 10, 5), database.ForgetLog(0)); err != nil {
		t.Fatal(err)
	}
	for server, want := range []int{0, 1} {
		lines, err := database.Log(server, LogQuery{Before: 10, Level: 7, Limit: 10})
		stops, problem := database.Stops(server, 10)
		if err != nil || problem != nil || len(lines) != want || len(stops) != want {
			t.Errorf("server %d: %d lines, %d stops, %v, %v", server, len(lines), len(stops), err, problem)
		}
	}
	if last, err := database.LastLogTime(0, 10); err != nil || last != 0 {
		t.Errorf("last = %d, %v", last, err)
	}
}

func TestFilesArePrivate(t *testing.T) {
	directory := t.TempDir()
	database := open(t, directory)
	if err := database.SaveSetting("test", 1); err != nil {
		t.Fatal(err)
	}
	files, err := os.ReadDir(directory)
	if err != nil || len(files) == 0 {
		t.Fatalf("files = %v, %v", files, err)
	}
	for _, file := range files {
		if info, err := file.Info(); err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("%s can be read by others: %v, %v", file.Name(), info.Mode(), err)
		}
	}
}
