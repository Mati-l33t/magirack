package proxmox

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/Mati-l33t/magirack/internal/certificate"
)

func TestSaver(t *testing.T) {
	permissions, status, answer := "", http.StatusOK, `"UPID:pve:1"`
	var order url.Values
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Header.Get("Authorization") != "PVEAPIToken=magirack-backup@pve!backup=secret":
			w.WriteHeader(http.StatusUnauthorized)
		case r.URL.Path == "/api2/json/access/permissions" && r.URL.RawQuery == "":
			io.WriteString(w, `{"data":`+permissions+`}`)
		case r.Method == http.MethodPost && r.URL.Path == "/api2/json/nodes/pve/vzdump":
			r.ParseForm()
			order = r.PostForm
			w.WriteHeader(status)
			io.WriteString(w, `{"data":`+answer+`}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	reading := Connection{URL: server.URL, TokenID: "magirack@pve!monitor", Secret: "other", Fingerprint: certificate.Fingerprint(server.Certificate())}
	token := Token{ID: "magirack-backup@pve!backup", Secret: "secret"}

	const both = `{"VM.Backup":1,"Datastore.AllocateSpace":1}`
	for _, step := range []struct {
		name, permissions, storage string
		err                        error
	}{
		{"one storage", `{"/vms":` + both + `,"/storage/pbs":` + both + `}`, "pbs", nil},
		{"not only backups there", `{"/vms":` + both + `,"/storage/pbs":` + both + `,"/storage/local":{"Datastore.Audit":1}}`, "pbs", nil},
		{"no guests", `{"/storage/pbs":` + both + `}`, "", ErrNoBackups},
		{"no storage", `{"/vms":` + both + `}`, "", ErrNoBackups},
		{"two storages", `{"/vms":` + both + `,"/storage/pbs":` + both + `,"/storage/local":` + both + `}`, "", ErrStorages},
		{"every storage", `{"/vms":` + both + `,"/storage/pbs":` + both + `,"/storage":` + both + `}`, "", ErrStorages},
		{"everything", `{"/":` + both + `,"/vms":` + both + `}`, "", ErrStorages},
	} {
		permissions = step.permissions
		if storage, err := FindBackupStorage(t.Context(), reading, token); storage != step.storage || !errors.Is(err, step.err) {
			t.Errorf("%s: %q, %v", step.name, storage, err)
		}
	}
	if _, err := FindBackupStorage(t.Context(), reading, Token{ID: token.ID, Secret: "wrong"}); !errors.Is(err, ErrUnauthorized) {
		t.Errorf("wrong token: %v", err)
	}

	saver, err := NewSaver(reading, BackupKey{Token: token, Storage: "pbs"})
	if err != nil {
		t.Fatal(err)
	}
	if task, err := saver.Backup(t.Context(), "pve", 101); err != nil || task != "UPID:pve:1" {
		t.Errorf("backup: %q, %v", task, err)
	}
	// The limit of the storage counts, and MagiRack never sets one of its own.
	if order.Get("vmid") != "101" || order.Get("storage") != "pbs" || order.Get("mode") != "snapshot" || order.Get("remove") != "1" || order.Has("prune-backups") {
		t.Errorf("order = %v", order)
	}
	answer = `"OK"`
	if _, err := saver.Backup(t.Context(), "pve", 101); !errors.Is(err, ErrNotStarted) {
		t.Errorf("a guest on another server: %v", err)
	}
	status = http.StatusForbidden
	if _, err := saver.Backup(t.Context(), "pve", 101); !errors.Is(err, ErrNoBackups) {
		t.Errorf("without the permission: %v", err)
	}
}
