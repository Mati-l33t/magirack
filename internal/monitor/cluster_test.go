package monitor

import (
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Mati-l33t/magirack/internal/certificate"
	"github.com/Mati-l33t/magirack/internal/proxmox"
	"github.com/Mati-l33t/magirack/internal/store"
)

// lab is a cluster of two servers. Its answers can change during a test.
type lab struct {
	mu      sync.Mutex
	answers map[string]string
}

func newLab() *lab {
	return &lab{answers: map[string]string{
		"/cluster/status": `[{"type":"cluster","name":"lab"},
			{"type":"node","name":"beta","nodeid":2,"ip":"127.0.0.3","online":1,"local":0},
			{"type":"node","name":"alpha","nodeid":1,"ip":"127.0.0.2","online":1,"local":1}]`,
		"/cluster/resources": `[{"type":"qemu","vmid":100,"node":"alpha","status":"running","name":"desktop"},
			{"type":"lxc","vmid":101,"node":"beta","status":"running","name":"web"},
			{"type":"storage","storage":"nas","node":"alpha","status":"available","shared":1},
			{"type":"storage","storage":"nas","node":"beta","status":"available","shared":1}]`,
		"/nodes/alpha/status":                `{"cpu":0.1,"uptime":50,"pveversion":"pve-manager/9.1.4/x"}`,
		"/nodes/beta/status":                 `{"cpu":0.2,"uptime":60,"pveversion":"pve-manager/9.1.4/x"}`,
		"/nodes/beta/lxc/101/interfaces":     `[{"name":"eth0","inet":"192.0.2.101/24"}]`,
		"/cluster/backup":                    `[]`,
		"/cluster/backup-info/not-backed-up": `[]`,
		"/nodes/alpha/tasks":                 `[]`,
		"/nodes/beta/tasks":                  `[{"upid":"UPID:beta:1","type":"vzdump","starttime":1000,"endtime":1090,"status":"OK"}]`,
		"/nodes/beta/tasks/UPID:beta:1/log":  `[{"t":"INFO: Starting Backup of VM 101 (lxc)"},{"t":"INFO: Finished Backup of VM 101 (00:01:30)"}]`,
	}}
}

func (l *lab) set(path, answer string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.answers[path] = answer
}

func (l *lab) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	l.mu.Lock()
	defer l.mu.Unlock()
	answer, ok := l.answers[strings.TrimPrefix(r.URL.Path, "/api2/json")]
	switch {
	case !ok:
		w.WriteHeader(http.StatusForbidden)
	case answer == "":
		w.WriteHeader(595)
	default:
		fmt.Fprintf(w, `{"data":%s}`, answer)
	}
}

func (l *lab) start(t *testing.T, listener net.Listener) (*httptest.Server, proxmox.Connection) {
	t.Helper()
	server := httptest.NewUnstartedServer(l)
	if listener != nil {
		server.Listener.Close()
		server.Listener = listener
	}
	server.Config.ErrorLog = slog.NewLogLogger(slog.DiscardHandler, slog.LevelError)
	server.StartTLS()
	t.Cleanup(server.Close)
	return server, proxmox.Connection{
		URL: server.URL, TokenID: "magirack@pve!monitor", Secret: "secret", Fingerprint: certificate.Fingerprint(server.Certificate()),
	}
}

func watch(t *testing.T, connection proxmox.Connection, members ...proxmox.Member) *Monitor {
	t.Helper()
	profiles := &Profiles{byKey: map[store.GuestKey]store.Profile{{Server: 3, Guest: 101}: {Name: "Website"}}}
	forget := func(int, string, string, []proxmox.Member) error { return nil }
	server := store.ProxmoxServer{ID: 3, Connection: &connection, Members: members}
	monitor, err := newMonitor(server, profiles, forget, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(monitor.close)
	return monitor
}

// overview lists every server with its problem and its guests.
func overview(monitor *Monitor) []string {
	<-monitor.collect()
	var list []string
	for _, state := range monitor.hosts() {
		line := state.ID
		if state.Problem != nil {
			line += " (" + state.Problem.Title + ")"
		}
		for _, guest := range state.Guests {
			line += fmt.Sprintf(" %s %s %t", guest.Key, guest.Name, guest.Running)
		}
		list = append(list, line)
	}
	return list
}

func expectOverview(t *testing.T, monitor *Monitor, want ...string) {
	t.Helper()
	if got := overview(monitor); !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestCluster(t *testing.T) {
	lab := newLab()
	_, connection := lab.start(t, nil)
	monitor := watch(t, connection)
	expectOverview(t, monitor, "3.alpha 3.100 desktop true", "3.beta 3.101 Website true")

	// A server that does not answer keeps its guests, and the other one stays.
	lab.set("/nodes/beta/status", "")
	expectOverview(t, monitor, "3.alpha 3.100 desktop true", "3.beta 3.101 Website true")
	expectOverview(t, monitor, "3.alpha 3.100 desktop true", "3.beta (Proxmox does not respond) 3.101 Website true")

	// Proxmox forgets the names on a server that is off.
	lab.set("/cluster/status", `[{"type":"node","name":"alpha","nodeid":1,"local":1},{"type":"node","name":"beta","nodeid":2,"online":0}]`)
	lab.set("/cluster/resources", `[{"type":"qemu","vmid":100,"node":"alpha","status":"running","name":"desktop"},
		{"type":"lxc","vmid":101,"node":"beta","status":"unknown"}]`)
	expectOverview(t, monitor, "3.alpha 3.100 desktop true", "3.beta (The server is offline) 3.101 Website false")
}

func TestGuestMovesInsideTheCluster(t *testing.T) {
	lab := newLab()
	_, connection := lab.start(t, nil)
	monitor := watch(t, connection)
	overview(monitor)
	for _, state := range monitor.hosts() {
		monitor.perform(monitor.nodes[state.Name].chores, state.Host)
	}
	if node, kind, err := monitor.LocateGuest(101); node != "beta" || kind != proxmox.KindLXC || err != nil {
		t.Errorf("before: %s %s %v", node, kind, err)
	}

	lab.set("/cluster/resources", `[{"type":"lxc","vmid":101,"node":"alpha","status":"running","name":"web"}]`)
	expectOverview(t, monitor, "3.alpha 3.101 Website true", "3.beta")
	if node, _, err := monitor.LocateGuest(101); node != "alpha" || err != nil {
		t.Errorf("after: %s %v", node, err)
	}
	backups, err := monitor.Backups("alpha")
	if err != nil || len(backups.Guests) != 1 || backups.Guests[0].Last == nil || !backups.Guests[0].Last.OK {
		t.Errorf("the backup from the other server is missing: %+v, %v", backups, err)
	}
	if address := monitor.hosts()[0].Guests[0].Address; address == nil || *address != "192.0.2.101" {
		t.Errorf("address = %v", address)
	}
	if tasks, err := monitor.GuestTasks(t.Context(), 101); err != nil || len(tasks) != 1 {
		t.Errorf("tasks = %+v, %v", tasks, err)
	}
}

func TestAnotherMemberAnswers(t *testing.T) {
	listeners := make([]net.Listener, 2)
	for index, address := range []string{"127.0.0.2:8006", "127.0.0.3:8006"} {
		listener, err := net.Listen("tcp", address)
		if err != nil {
			t.Skip("the port of Proxmox is not free: ", err)
		}
		listeners[index] = listener
	}
	lab := newLab()
	alpha, connection := lab.start(t, listeners[0])
	_, other := lab.start(t, listeners[1])
	members := []proxmox.Member{
		{Name: "alpha", Address: "127.0.0.2", Fingerprint: connection.Fingerprint},
		{Name: "beta", Address: "127.0.0.3", Fingerprint: other.Fingerprint},
	}
	monitor := watch(t, connection, members...)
	expectOverview(t, monitor, "3.alpha 3.100 desktop true", "3.beta 3.101 Website true")

	alpha.CloseClientConnections()
	alpha.Close()
	lab.set("/cluster/status", `[{"type":"node","name":"alpha","nodeid":1,"online":0},{"type":"node","name":"beta","nodeid":2,"ip":"127.0.0.3","local":1}]`)
	expectOverview(t, monitor, "3.alpha (The server is offline) 3.100 desktop true", "3.beta 3.101 Website true")
	if url := monitor.Path().URL; url != "https://127.0.0.3:8006" {
		t.Errorf("path = %s", url)
	}

	// The key must not go to a server whose certificate is unknown.
	members[1].Fingerprint = ""
	careful := watch(t, connection, members...)
	expectOverview(t, careful, "3.alpha (Proxmox does not respond)", "3.beta (Proxmox does not respond)")
}
