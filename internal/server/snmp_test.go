package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/gosnmp/gosnmp"

	"github.com/Mati-l33t/magirack/internal/snmp/snmptest"
)

func TestGateway(t *testing.T) {
	routes := "Iface\tDestination\tGateway\tFlags\n" +
		"eth0\t000200C0\t00000000\t0001\n" +
		"eth0\t00000000\t010200C0\t0003\n"
	if got := gateway(routes); got != "192.0.2.1" {
		t.Errorf("got %q", got)
	}
	if got := gateway("nonsense"); got != "" {
		t.Errorf("got %q", got)
	}
}

func TestFirewallConnection(t *testing.T) {
	app := newApp(t)
	app.expect(http.StatusUnauthorized, app.send("GET", "/api/firewall", ""))
	app.setUp()

	info := func() (info snmpInfo) {
		t.Helper()
		response := app.send("GET", "/api/firewall", "")
		app.expect(http.StatusOK, response)
		if err := json.Unmarshal(response.Body.Bytes(), &info); err != nil {
			t.Fatal(err)
		}
		return info
	}
	first := info()
	if first.Connected || len(first.Community) < 20 || info().Community != first.Community {
		t.Fatalf("the community string has to be long and stay the same: %+v", first)
	}
	for _, form := range []string{`{"address":"http://192.0.2.1"}`, `{"address":"192.0.2.1","community":"a#b"}`} {
		app.expect(http.StatusBadRequest, app.send("PUT", "/api/firewall", form))
	}

	agent, err := snmptest.Start("127.0.0.1:0", first.Community)
	if err != nil {
		t.Fatal(err)
	}
	defer agent.Close()
	address := fmt.Sprintf(`{"address":"127.0.0.1:%d"}`, agent.Port())
	agent.Set("1.3.6.1.2.1.1.5.0", gosnmp.OctetString, "gateway")
	app.expect(http.StatusBadGateway, app.send("PUT", "/api/firewall", address))
	agent.Set("1.3.6.1.4.1.12325.1.200.1.1.1.0", gosnmp.Integer, 1)
	app.expect(http.StatusNoContent, app.send("PUT", "/api/firewall", address))
	if connected := info(); !connected.Connected || connected.Community != "" || connected.Address != "127.0.0.1" {
		t.Errorf("connected = %+v", connected)
	}
	// The saved community string is only for the address that it belongs to.
	app.expect(http.StatusBadRequest, app.send("PUT", "/api/firewall", `{"address":"192.0.2.1"}`))
	app.expect(http.StatusNoContent, app.send("PUT", "/api/firewall", address))

	app.expect(http.StatusNoContent, app.send("DELETE", "/api/firewall", ""))
	if last := info(); last.Connected || last.Community == first.Community {
		t.Errorf("after disconnecting = %+v", last)
	}
}

func TestSwitchConnection(t *testing.T) {
	app := newApp(t)
	app.setUp()
	response := app.send("GET", "/api/switch", "")
	app.expect(http.StatusOK, response)
	var info snmpInfo
	if err := json.Unmarshal(response.Body.Bytes(), &info); err != nil {
		t.Fatal(err)
	}
	if len(info.Community) != 20 {
		t.Errorf("community = %q, Zyxel switches take up to 20 characters", info.Community)
	}
	app.expect(http.StatusBadRequest, app.send("PUT", "/api/switch", `{"address":"192.0.2.1","community":"two words"}`))

	agent, err := snmptest.Start("127.0.0.1:0", info.Community)
	if err != nil {
		t.Fatal(err)
	}
	defer agent.Close()
	address := fmt.Sprintf(`{"address":"127.0.0.1:%d"}`, agent.Port())
	agent.Set("1.3.6.1.2.1.1.5.0", gosnmp.OctetString, "switch")
	app.expect(http.StatusBadGateway, app.send("PUT", "/api/switch", address))
	for _, port := range []string{"1", "2"} {
		agent.Set("1.3.6.1.2.1.2.2.1.3."+port, gosnmp.Integer, 6)
	}
	app.expect(http.StatusNoContent, app.send("PUT", "/api/switch", address))
	app.expect(http.StatusNoContent, app.send("DELETE", "/api/switch", ""))
}
