package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/Mati-l33t/magirack/internal/nas"
	"github.com/Mati-l33t/magirack/internal/pbs/pbstest"
)

func TestBackupServer(t *testing.T) {
	server := pbstest.Start()
	defer server.Close()
	app := newApp(t)
	defer app.monitor.Close()
	app.expect(http.StatusUnauthorized, app.send("POST", "/api/nas/pbs", "{}"))
	app.expect(http.StatusUnauthorized, app.send("GET", "/api/nas/0/backups", ""))
	app.setUp()

	form := func(secret, fingerprint string) string {
		return fmt.Sprintf(`{"address":%q,"tokenId":%q,"secret":%q,"fingerprint":%q}`, server.URL, pbstest.TokenID, secret, fingerprint)
	}
	app.expect(http.StatusBadRequest, app.send("POST", "/api/nas/pbs", `{"code":"nonsense"}`))
	app.expect(http.StatusBadRequest, app.send("POST", "/api/nas/pbs", `{"address":"192.0.2.30","tokenId":"root@pam","secret":"b"}`))
	app.expect(http.StatusBadGateway, app.send("POST", "/api/nas/pbs", form("wrong", server.Fingerprint())))
	refused := server.Refused()
	response := app.send("POST", "/api/nas/pbs", form("wrong", ""))
	app.expect(http.StatusConflict, response)
	if !strings.Contains(response.Body.String(), server.Fingerprint()) || server.Refused() != refused {
		t.Errorf("question = %s, want the fingerprint before the token is sent", response.Body)
	}
	server.Set("nodes/localhost/status", "")
	response = app.send("POST", "/api/nas/pbs", form(pbstest.Secret, server.Fingerprint()))
	app.expect(http.StatusBadGateway, response)
	if !strings.Contains(response.Body.String(), "role Audit") {
		t.Errorf("without the role: %s", response.Body)
	}
	server.Set("nodes/localhost/status", `{"cpu":0.1,"memory":{"total":100,"used":50}}`)

	app.connects("/api/nas/pbs", `{"code":"`+server.Code()+`"}`, 0)
	app.waitForNAS(0)
	response = app.send("GET", "/api/nas", "")
	if body := response.Body.String(); !strings.Contains(body, `"backup":true`) || !strings.Contains(body, nas.BackupServer) || strings.Contains(body, pbstest.Secret) {
		t.Errorf("got %s, want the connection without its secret", body)
	}
	response = app.send("GET", "/api/nas/0/backups", "")
	app.expect(http.StatusOK, response)
	var list nas.BackupList
	if err := json.Unmarshal(response.Body.Bytes(), &list); err != nil || len(list.Groups) != 3 || len(list.Stores) != 2 {
		t.Errorf("backups = %s (%v)", response.Body, err)
	}
	if devices, err := SavedNAS(app.store); err != nil || len(devices) != 1 || devices[0].Client.System() != nas.BackupServer {
		t.Errorf("after a restart: %v, %v", devices, err)
	}

	// There is nothing to control on it.
	app.enableTwoFactor()
	app.expect(http.StatusConflict, app.send("PUT", "/api/nas/0/control", `{"code":""}`))
	app.expect(http.StatusConflict, app.send("POST", "/api/nas/0/power", `{"kind":"container","name":"a","action":"stop"}`))
	// The same address again is the same server.
	app.connects("/api/nas/pbs", `{"code":"`+server.Code()+`"}`, 0)
	app.expect(http.StatusNoContent, app.send("DELETE", "/api/nas/0", ""))
	app.expect(http.StatusNotFound, app.send("GET", "/api/nas/0/backups", ""))
}
