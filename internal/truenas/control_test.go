package truenas

import (
	"encoding/base64"
	"errors"
	"testing"

	"github.com/Mati-l33t/magirack/internal/nas"
	"github.com/Mati-l33t/magirack/internal/truenas/truenastest"
)

func controller(t *testing.T, server *truenastest.Server) *Controller {
	t.Helper()
	reading := Connection{URL: server.URL, User: truenastest.User, Key: truenastest.Key, Fingerprint: server.Fingerprint()}
	control, err := NewController(reading, Key{truenastest.ControlUser, truenastest.ControlKey})
	if err != nil {
		t.Fatal(err)
	}
	return control
}

func TestControllerTest(t *testing.T) {
	server := truenastest.Start(truenastest.Answers())
	defer server.Close()
	control := controller(t, server)
	if err := control.Test(t.Context()); err != nil {
		t.Error(err)
	}
	server.Set("auth.me", `{"privilege":{"roles":{"$set":["READONLY_ADMIN","APPS_READ"]}}}`)
	if err := control.Test(t.Context()); !errors.Is(err, nas.ErrUnauthorized) {
		t.Errorf("error = %v for a user who may only read", err)
	}
}

func TestDo(t *testing.T) {
	const instance = `[{"id":"dns","name":"dns","type":"CONTAINER","status":"RUNNING"}]`
	for name, test := range map[string]struct {
		order   nas.Order
		answers map[string]string
		method  string
		params  string
		refused string
	}{
		"stop an app":       {nas.Order{Kind: "container", Name: "jellyfin", Action: "shutdown"}, nil, "app.stop", `["jellyfin"]`, ""},
		"restart an app":    {nas.Order{Kind: "container", Name: "jellyfin", Action: "reboot"}, nil, "app.redeploy", `["jellyfin"]`, ""},
		"force an app":      {nas.Order{Kind: "container", Name: "jellyfin", Action: "stop"}, nil, "", "", "TrueNAS cannot force an app to stop"},
		"start a VM":        {nas.Order{Kind: "vm", Name: "lab", Action: "start"}, map[string]string{"vm.query": `[{"id":2,"name":"lab"}]`}, "vm.start", `[2]`, ""},
		"force a container": {nas.Order{Kind: "lxc", Name: "dns", Action: "stop"}, map[string]string{"virt.instance.query": instance, "virt.instance.stop": "7"}, "virt.instance.stop", `["dns",{"force":true}]`, ""},
		"stop a container":  {nas.Order{Kind: "lxc", Name: "dns", Action: "shutdown"}, map[string]string{"virt.instance.query": instance, "virt.instance.stop": "7"}, "virt.instance.stop", `["dns",{"timeout":60}]`, ""},
		"newer containers":  {nas.Order{Kind: "lxc", Name: "dns", Action: "shutdown"}, map[string]string{"container.query": `[{"id":4,"name":"dns"}]`, "container.stop": "7"}, "container.stop", `[4]`, ""},
		"unknown machine":   {nas.Order{Kind: "lxc", Name: "gone", Action: "start"}, map[string]string{"container.query": "[]"}, "", "", "There is no machine with this name"},
		"failed job": {nas.Order{Kind: "container", Name: "jellyfin", Action: "shutdown"},
			map[string]string{"core.get_jobs": `[{"id":7,"state":"FAILED","error":"[EFAULT] Failed to stop\nmore"}]`}, "app.stop", `["jellyfin"]`, "Failed to stop"},
		"unknown action": {nas.Order{Kind: "container", Name: "jellyfin", Action: "delete"}, nil, "", "", "Unknown action"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			server := truenastest.Start(truenastest.Answers())
			defer server.Close()
			for method, answer := range test.answers {
				server.Set(method, answer)
			}
			err := controller(t, server).Do(t.Context(), test.order)
			var refusal nas.RefusedError
			switch {
			case test.refused == "" && err != nil:
				t.Error(err)
			case test.refused != "" && (!errors.As(err, &refusal) || refusal.Reason != test.refused):
				t.Errorf("error = %v, want %q", err, test.refused)
			}
			if got := server.Params(test.method); test.method != "" && got != test.params {
				t.Errorf("%s was called with %s, want %s", test.method, got, test.params)
			}
		})
	}
}

func TestParseKey(t *testing.T) {
	code := base64.StdEncoding.EncodeToString([]byte(`{"id":4,"username":"magirack-control","key":"4-secret"}` + "\n"))
	if key, err := ParseKey(code[:20] + "\n" + code[20:]); err != nil || key != (Key{"magirack-control", "4-secret"}) {
		t.Errorf("got %+v, %v", key, err)
	}
	for _, code := range []string{"", "nonsense", base64.StdEncoding.EncodeToString([]byte(`{"key":"x"}`))} {
		if _, err := ParseKey(code); !errors.Is(err, ErrCode) {
			t.Errorf("%q: error = %v", code, err)
		}
	}
}
