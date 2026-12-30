package server

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Mati-l33t/magirack/internal/certificate"
)

// authenticator returns the code that an authenticator app would show.
func authenticator(t *testing.T, secret string, at time.Time) string {
	t.Helper()
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil {
		t.Fatal(err)
	}
	mac := hmac.New(sha1.New, key)
	binary.Write(mac, binary.BigEndian, at.Unix()/30)
	sum := mac.Sum(nil)
	return fmt.Sprintf("%06d", binary.BigEndian.Uint32(sum[sum[19]&15:])&0x7fffffff%1_000_000)
}

func (a *app) enableTwoFactor() (secret string, recovery []string) {
	a.t.Helper()
	response := a.send("POST", "/api/two-factor/setup", "")
	a.expect(http.StatusOK, response)
	var setup twoFactorSetup
	if err := json.Unmarshal(response.Body.Bytes(), &setup); err != nil {
		a.t.Fatal(err)
	}
	if setup.Size < 21 || !strings.HasPrefix(setup.Path, "M0 0h1v1h-1z") {
		a.t.Errorf("QR code = %d %.40q", setup.Size, setup.Path)
	}
	code := authenticator(a.t, setup.Secret, time.Now())
	response = a.send("PUT", "/api/two-factor", `{"password":"`+password+`","code":"`+code+`"}`)
	a.expect(http.StatusOK, response)
	var result struct{ RecoveryCodes []string }
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		a.t.Fatal(err)
	}
	return setup.Secret, result.RecoveryCodes
}

func TestTwoFactorLogin(t *testing.T) {
	app := newApp(t)
	app.expect(http.StatusUnauthorized, app.send("POST", "/api/two-factor/setup", ""))
	app.setUp()
	app.expect(http.StatusConflict, app.send("PUT", "/api/two-factor", `{"password":"`+password+`","code":"123456"}`))
	_, recovery := app.enableTwoFactor()

	app.cookie = nil
	response := app.send("POST", "/api/login", `{"password":"`+password+`"}`)
	app.expect(http.StatusUnauthorized, response)
	if !strings.Contains(response.Body.String(), `"codeNeeded":true`) || app.cookie != nil {
		t.Errorf("a password alone must only ask for the code: %s", response.Body)
	}
	app.expect(http.StatusUnauthorized, app.send("GET", "/api/two-factor", ""))
	app.expect(http.StatusForbidden, app.send("POST", "/api/login", `{"password":"`+password+`","code":"AAAA-AAAA-AAAA"}`))
	app.expect(http.StatusOK, app.send("POST", "/api/login", `{"password":"`+password+`","code":"`+recovery[0]+`"}`))
	app.expect(http.StatusOK, app.send("GET", "/api/two-factor", ""))
	app.expect(http.StatusForbidden, app.send("DELETE", "/api/two-factor", `{"password":"wrong","code":"`+recovery[1]+`"}`))
	app.expect(http.StatusNoContent, app.send("DELETE", "/api/two-factor", `{"password":"`+password+`","code":"`+recovery[1]+`"}`))
}

// powerServer knows one container with the ID 101.
func powerServer(t *testing.T, orders *[]string) *httptest.Server {
	t.Helper()
	answers := map[string]string{
		"/nodes":              `[{"node":"pve","local":1,"status":"online"}]`,
		"/cluster/status":     `[{"type":"node","name":"pve","local":1,"online":1}]`,
		"/nodes/pve/status":   `{"cpu":0.1,"pveversion":"pve-manager/9.1.4/x"}`,
		"/cluster/resources":  `[{"type":"lxc","vmid":101,"node":"pve","status":"running","name":"web"}]`,
		"/access/permissions": `{"/vms":{"VM.PowerMgmt":1}}`,
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/api2/json")
		if r.Method == http.MethodPost {
			key := "magirack-control@pve!power=secret"
			if strings.HasSuffix(path, "/vzdump") {
				key = "magirack-backup@pve!backup=secret"
			}
			if !strings.Contains(r.Header.Get("Authorization"), key) {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			*orders = append(*orders, path)
			io.WriteString(w, `{"data":"UPID:pve:1"}`)
			return
		}
		answer, ok := answers[path]
		if path == "/access/permissions" && strings.Contains(r.Header.Get("Authorization"), "magirack-backup@pve!backup=secret") {
			answer = `{"/vms":{"VM.Backup":1},"/storage/vault":{"Datastore.AllocateSpace":1}}`
		}
		if !ok {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		io.WriteString(w, `{"data":`+answer+`}`)
	}))
	t.Cleanup(server.Close)
	return server
}

func TestGuestControl(t *testing.T) {
	var orders []string
	server := powerServer(t, &orders)
	app := newApp(t)
	power := func(action string) *httptest.ResponseRecorder {
		return app.send("POST", "/api/guests/1.101/power", `{"action":"`+action+`"}`)
	}
	app.expect(http.StatusUnauthorized, power("stop"))
	app.setUp()

	token := func(id string) string {
		return base64.StdEncoding.EncodeToString([]byte(`{"full-tokenid":"` + id + `","value":"secret"}`))
	}
	enable := `{"code":"` + token("magirack-control@pve!power") + `"}`
	app.expect(http.StatusNotFound, app.send("PUT", "/api/proxmox/1/control", enable))

	form := fmt.Sprintf(`{"address":%q,"tokenId":"magirack@pve!monitor","secret":"other","fingerprint":%q}`,
		server.URL, certificate.Fingerprint(server.Certificate()))
	app.expect(http.StatusNoContent, app.send("POST", "/api/proxmox", form))
	app.expect(http.StatusConflict, app.send("PUT", "/api/proxmox/1/control", enable))
	app.expect(http.StatusConflict, power("stop"))
	app.enableTwoFactor()
	app.expect(http.StatusConflict, power("stop"))
	app.expect(http.StatusBadRequest, app.send("PUT", "/api/proxmox/1/control", `{"code":"nonsense"}`))
	app.expect(http.StatusNoContent, app.send("PUT", "/api/proxmox/1/control", enable))
	if response := app.send("GET", "/api/proxmox/1/control", ""); !strings.Contains(response.Body.String(), `"enabled":true`) ||
		strings.Contains(response.Body.String(), "secret") {
		t.Errorf("control = %s", response.Body)
	}

	deadline := time.Now().Add(5 * time.Second)
	response := power("shutdown")
	for response.Code == http.StatusBadGateway && time.Now().Before(deadline) {
		// The monitor has not seen the guests yet.
		time.Sleep(20 * time.Millisecond)
		response = power("shutdown")
	}
	app.expect(http.StatusOK, response)
	if len(orders) != 1 || orders[0] != "/nodes/pve/lxc/101/status/shutdown" {
		t.Errorf("orders = %q", orders)
	}
	app.expect(http.StatusNotFound, app.send("POST", "/api/guests/1.999/power", `{"action":"stop"}`))

	app.expect(http.StatusNoContent, app.send("DELETE", "/api/proxmox/1/control", ""))
	app.expect(http.StatusConflict, power("stop"))
	if len(orders) != 1 {
		t.Errorf("orders after turning it off = %q", orders)
	}
}

func TestGuestBackup(t *testing.T) {
	var orders []string
	server := powerServer(t, &orders)
	app := newApp(t)
	backup := func() *httptest.ResponseRecorder { return app.send("POST", "/api/guests/1.101/backup", "{}") }
	app.expect(http.StatusUnauthorized, backup())
	app.setUp()
	form := fmt.Sprintf(`{"address":%q,"tokenId":"magirack@pve!monitor","secret":"other","fingerprint":%q}`,
		server.URL, certificate.Fingerprint(server.Certificate()))
	app.expect(http.StatusNoContent, app.send("POST", "/api/proxmox", form))

	code := func(id string) string {
		return `{"code":"` + base64.StdEncoding.EncodeToString([]byte(`{"full-tokenid":"`+id+`","value":"secret"}`)) + `"}`
	}
	enable := code("magirack-backup@pve!backup")
	app.expect(http.StatusConflict, app.send("PUT", "/api/proxmox/1/backups", enable))
	app.enableTwoFactor()
	app.expect(http.StatusConflict, backup())
	// The token for start and stop must not be taken for this.
	app.expect(http.StatusBadGateway, app.send("PUT", "/api/proxmox/1/backups", code("magirack-control@pve!power")))
	app.expect(http.StatusNoContent, app.send("PUT", "/api/proxmox/1/backups", enable))
	if body := app.send("GET", "/api/proxmox/1/backups", "").Body.String(); !strings.Contains(body, `"storage":"vault"`) || strings.Contains(body, "secret") {
		t.Errorf("control = %s", body)
	}
	app.expect(http.StatusConflict, app.send("POST", "/api/guests/1.101/power", `{"action":"stop"}`))

	deadline := time.Now().Add(5 * time.Second)
	response := backup()
	for response.Code == http.StatusBadGateway && time.Now().Before(deadline) {
		// The monitor has not seen the guests yet.
		time.Sleep(20 * time.Millisecond)
		response = backup()
	}
	app.expect(http.StatusNoContent, response)
	app.expect(http.StatusConflict, backup())
	if len(orders) != 1 || orders[0] != "/nodes/pve/vzdump" {
		t.Errorf("orders = %q", orders)
	}
	app.expect(http.StatusNotFound, app.send("POST", "/api/guests/1.999/backup", "{}"))

	app.expect(http.StatusNoContent, app.send("DELETE", "/api/proxmox/1/backups", ""))
	app.expect(http.StatusConflict, backup())
	if len(orders) != 1 {
		t.Errorf("orders after turning it off = %q", orders)
	}
}
