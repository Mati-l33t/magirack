package store

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Mati-l33t/magirack/internal/linuxnas"
	"github.com/Mati-l33t/magirack/internal/proxmox"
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
	if err != nil || !reflect.DeepEqual(signs, Signs{Servers: map[string]string{"1": "Atlas"}, NAS: "Vault"}) {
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
	members := []proxmox.Member{{Name: "pve1", Address: "192.0.2.10"}}
	for _, err := range []error{
		database.SaveProxmoxPower(1, token), database.SaveProxmoxConsoles(2, token), database.SaveProxmoxMembers(1, "uno", members),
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
		{ID: 1, Identity: "uno", Connection: connection, Members: members, Power: token},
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
	for _, id := range []string{"own", "linked", "unused"} {
		if err := database.SaveIcon(id, Icon{MediaType: "image/png", Content: []byte{1}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := database.DeleteUnusedIcons(-time.Hour); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]bool{"own": true, "linked": true, "unused": false} {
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

func TestDockerServers(t *testing.T) {
	database := open(t, t.TempDir())
	first := linuxnas.Connection{Addresses: []string{"192.0.2.7:22"}, HostKey: "a"}
	second := linuxnas.Connection{Addresses: []string{"192.0.2.8:22"}, HostKey: "b"}
	for want, connection := range []linuxnas.Connection{first, second} {
		if id, err := database.ConnectDocker(connection); err != nil || id != want+1 {
			t.Errorf("number = %d (%v), want %d", id, err, want+1)
		}
	}
	if err := errors.Join(database.SaveDockerControl(1, "one", true), database.SaveDockerControl(2, "two", false), database.DisconnectDocker(1)); err != nil {
		t.Fatal(err)
	}
	// Nothing may be allowed on a server that is gone.
	if err := database.SaveDockerControl(1, "late", true); err != nil {
		t.Fatal(err)
	}
	if servers, err := database.DockerServers(); err != nil || !reflect.DeepEqual(servers, []DockerServer{{2, second, "two", false}}) {
		t.Errorf("servers = %+v, %v", servers, err)
	}
	first.Addresses = []string{"192.0.2.9:22"}
	if id, err := database.ConnectDocker(first); err != nil || id != 1 {
		t.Errorf("number of a known server = %d, %v", id, err)
	}
	if servers, err := database.DockerServers(); err != nil || !reflect.DeepEqual(servers[0], DockerServer{ID: 1, Connection: first}) {
		t.Errorf("servers = %+v, %v", servers, err)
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
