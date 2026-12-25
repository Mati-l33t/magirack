package proxmox

import (
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/Mati-l33t/magirack/internal/certificate"
)

func TestController(t *testing.T) {
	var requests []string
	permissions := `{"data":{"/vms":{"VM.PowerMgmt":1}}}`
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "PVEAPIToken=magirack-control@pve!power=secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Method == http.MethodGet {
			io.WriteString(w, permissions)
			return
		}
		body, _ := io.ReadAll(r.Body)
		requests = append(requests, r.URL.Path+" "+string(body))
		if r.URL.Path == "/api2/json/nodes/pve/lxc/101/status/stop" && len(body) > 0 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		io.WriteString(w, `{"data":"UPID:pve:1"}`)
	}))
	defer server.Close()

	token, err := ParseTokenCode(base64.StdEncoding.EncodeToString([]byte(`{"full-tokenid":"magirack-control@pve!power","info":{"privsep":"1"},"value":"secret"}`)))
	if err != nil {
		t.Fatal(err)
	}
	reading := Connection{URL: server.URL, TokenID: "magirack@pve!monitor", Secret: "other", Fingerprint: certificate.Fingerprint(server.Certificate())}
	controller, err := NewController(reading, token)
	if err != nil {
		t.Fatal(err)
	}
	if err := controller.Test(t.Context()); err != nil {
		t.Errorf("test: %v", err)
	}
	permissions = `{"data":{"/vms":{"VM.Audit":1}}}`
	if err := controller.Test(t.Context()); !errors.Is(err, ErrNoControl) {
		t.Errorf("without the privilege: %v", err)
	}

	for _, step := range []struct {
		kind   string
		guest  int
		action string
	}{{KindVM, 100, "start"}, {KindVM, 100, "stop"}, {KindLXC, 101, "stop"}} {
		if task, err := controller.Power(t.Context(), "pve", step.kind, step.guest, step.action); err != nil || task != "UPID:pve:1" {
			t.Errorf("%+v: %q, %v", step, task, err)
		}
	}
	if _, err := controller.Power(t.Context(), "pve", KindVM, 100, "../config"); err == nil {
		t.Error("an unknown action has to fail")
	}
	want := []string{
		"/api2/json/nodes/pve/qemu/100/status/start ",
		"/api2/json/nodes/pve/qemu/100/status/stop overrule-shutdown=1",
		"/api2/json/nodes/pve/lxc/101/status/stop overrule-shutdown=1",
		"/api2/json/nodes/pve/lxc/101/status/stop ",
	}
	if !slices.Equal(requests, want) {
		t.Errorf("requests = %q", requests)
	}
}

func TestParseTokenCode(t *testing.T) {
	for _, code := range []string{"", "nonsense", base64.StdEncoding.EncodeToString([]byte(`{"full-tokenid":"root","value":"x"}`))} {
		if _, err := ParseTokenCode(code); !errors.Is(err, ErrCode) {
			t.Errorf("ParseTokenCode(%q) = %v", code, err)
		}
	}
}
