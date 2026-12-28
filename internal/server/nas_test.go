package server

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/Mati-l33t/magirack/internal/linuxnas"
	"github.com/Mati-l33t/magirack/internal/linuxnas/linuxnastest"
)

// ownAddress returns an address of this computer that the setup commands could print.
func ownAddress(t *testing.T) string {
	t.Helper()
	addresses, err := net.InterfaceAddrs()
	if err != nil {
		t.Fatal(err)
	}
	for _, address := range addresses {
		if found, ok := address.(*net.IPNet); ok && found.IP.IsGlobalUnicast() && found.IP.To4() != nil {
			return found.IP.String()
		}
	}
	t.Skip("this computer has no network")
	return ""
}

// prepared stands in for a server where the owner ran some setup commands. It
// returns the connection code.
func prepared(t *testing.T, host ssh.Signer, commands *[]string, orders *[]string) string {
	t.Helper()
	server := linuxnastest.Server{
		Host: host,
		Accepts: func(user, key string) bool {
			for _, text := range *commands {
				if strings.Contains(text, key) && strings.Contains(text, "useradd --system") && strings.Contains(text, "echo '"+user+" ALL=") {
					return true
				}
			}
			return false
		},
		Answer: func(user, input string) string {
			if user == "magirack" {
				return `{"name":"crane","system":"Debian","uptime":60,"containers":[{"name":"web","image":"nginx","running":true}]}` + "\n"
			}
			*orders = append(*orders, strings.TrimSpace(input))
			return `{"done":true}` + "\n"
		},
	}
	address := ownAddress(t)
	_, port, err := net.SplitHostPort(server.Start(t, address))
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(fmt.Appendf(nil, "%s|%s|%s\n", address, port, linuxnastest.Authorized(host.PublicKey())))
}

func newHostKey(t *testing.T) ssh.Signer {
	t.Helper()
	key, err := linuxnas.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	host, err := ssh.ParsePrivateKey([]byte(key))
	if err != nil {
		t.Fatal(err)
	}
	return host
}

// setupCommands returns the commands that a page shows, which never contain a private key.
func (a *app) setupCommands(path string) string {
	a.t.Helper()
	response := a.send("GET", path, "")
	a.expect(http.StatusOK, response)
	var info struct{ Commands string }
	if err := json.Unmarshal(response.Body.Bytes(), &info); err != nil {
		a.t.Fatal(err)
	}
	if info.Commands == "" || strings.Contains(response.Body.String(), "PRIVATE KEY") {
		a.t.Fatalf("%s: no commands, or the private key left the server", path)
	}
	return info.Commands
}

// connects sends a form and expects the number of the server.
func (a *app) connects(path, form string, want int) {
	a.t.Helper()
	response := a.send("POST", path, form)
	a.expect(http.StatusOK, response)
	if body := strings.TrimSpace(response.Body.String()); body != fmt.Sprintf(`{"id":%d}`, want) {
		a.t.Errorf("answer = %s, want the number %d", body, want)
	}
}

func TestNASServers(t *testing.T) {
	app := newApp(t)
	defer app.monitor.Close()
	app.expect(http.StatusUnauthorized, app.send("GET", "/api/nas", ""))
	app.setUp()

	var ran, orders []string
	host := newHostKey(t)
	form := func(kind, code string) string { return `{"kind":"` + kind + `","code":"` + code + `"}` }
	code, copied := prepared(t, host, &ran, &orders), prepared(t, host, &ran, &orders)
	app.expect(http.StatusBadRequest, app.send("POST", "/api/nas", form("docker", "nonsense")))
	app.expect(http.StatusBadRequest, app.send("POST", "/api/nas", form("toaster", code)))
	app.expect(http.StatusBadGateway, app.send("POST", "/api/nas", form("docker", code)))
	reading := app.setupCommands("/api/nas")
	if app.setupCommands("/api/nas") != reading {
		t.Error("the commands have to stay the same until a server is connected")
	}
	ran = append(ran, reading)
	for range 2 {
		app.connects("/api/nas", form("docker", code), 1)
	}
	app.waitForNAS(1)
	// A copy with the same host key must not take the place of the first one.
	for _, kind := range []string{"docker", "nas"} {
		response := app.send("POST", "/api/nas", form(kind, copied))
		app.expect(http.StatusConflict, response)
		if !strings.Contains(response.Body.String(), "same SSH host key as crane") {
			t.Errorf("answer = %s", response.Body)
		}
	}
	// One server is either a NAS or a Docker server.
	app.expect(http.StatusConflict, app.send("POST", "/api/nas", form("nas", code)))
	app.connects("/api/nas", form("nas", prepared(t, newHostKey(t), &ran, &orders)), 0)
	app.connects("/api/nas", form("nas", prepared(t, newHostKey(t), &ran, &orders)), 2)
	if devices, err := SavedNAS(app.store); err != nil || len(devices) != 3 || devices[0].Kind != "nas" || devices[1].Kind != "docker" {
		t.Errorf("after a restart: %+v, %v", devices, err)
	}

	app.expect(http.StatusNotFound, app.send("GET", "/api/nas/7/control", ""))
	app.expect(http.StatusNotFound, app.send("GET", "/api/nas/first/control", ""))
	const restart = `{"kind":"container","name":"web","action":"reboot"}`
	app.expect(http.StatusConflict, app.send("PUT", "/api/nas/1/control", "{}"))
	app.enableTwoFactor()
	app.expect(http.StatusConflict, app.send("POST", "/api/nas/1/power", restart))
	control := app.setupCommands("/api/nas/1/control")
	if control == app.setupCommands("/api/nas/2/control") {
		t.Error("two servers have the same key for control")
	}
	app.expect(http.StatusBadGateway, app.send("PUT", "/api/nas/1/control", "{}"))
	ran = append(ran, control)
	app.expect(http.StatusNoContent, app.send("PUT", "/api/nas/1/control", "{}"))
	app.expect(http.StatusNoContent, app.send("POST", "/api/nas/1/power", restart))
	app.expect(http.StatusConflict, app.send("POST", "/api/nas/2/power", restart))
	app.expect(http.StatusBadGateway, app.send("POST", "/api/nas/1/power", `{"kind":"container","name":"web","action":"remove"}`))
	if len(orders) != 2 || orders[1] != restart {
		t.Errorf("orders = %q", orders)
	}

	app.expect(http.StatusNoContent, app.send("PUT", "/api/signs", `{"nas":{"1":" Crane ","2":"Attic"}}`))
	app.expect(http.StatusNotFound, app.send("PUT", "/api/signs", `{"nas":{"7":"Crane"}}`))
	if signs, err := app.store.Signs(); err != nil || signs.NAS[1] != "Crane" || signs.NAS[2] != "Attic" {
		t.Errorf("signs = %+v, %v", signs, err)
	}
	app.expect(http.StatusNotFound, app.send("PUT", "/api/nas/profile", `{"server":2,"kind":"container","name":"media","profile":{"name":"Films"}}`))
	app.expect(http.StatusNoContent, app.send("PUT", "/api/nas/profile", `{"server":2,"kind":"container","name":"web","profile":{"name":"Shop"}}`))

	// Turning it off makes the old key useless.
	app.expect(http.StatusNoContent, app.send("DELETE", "/api/nas/1/control", ""))
	app.expect(http.StatusConflict, app.send("POST", "/api/nas/1/power", restart))
	if app.setupCommands("/api/nas/1/control") == control {
		t.Error("the key for control is still the same")
	}

	for _, id := range []string{"0", "2"} {
		app.expect(http.StatusNoContent, app.send("DELETE", "/api/nas/"+id, ""))
		app.expect(http.StatusNotFound, app.send("DELETE", "/api/nas/"+id, ""))
	}
	if app.setupCommands("/api/nas") != reading {
		t.Error("the Docker server lost its key together with the NAS")
	}
	app.expect(http.StatusNoContent, app.send("DELETE", "/api/nas/1", ""))
	if app.setupCommands("/api/nas") == reading {
		t.Error("the key outlives the last server")
	}
	app.expect(http.StatusBadGateway, app.send("POST", "/api/nas", form("docker", code)))
	ran = []string{app.setupCommands("/api/nas")}
	app.connects("/api/nas", form("nas", code), 3)
	app.expect(http.StatusConflict, app.send("POST", "/api/nas", form("docker", code)))
}

// A server that was installed again has another host key, and keeps its names.
func TestReplacedNAS(t *testing.T) {
	app := newApp(t)
	defer app.monitor.Close()
	app.setUp()
	app.enableTwoFactor()
	var ran, orders []string
	first, second := prepared(t, newHostKey(t), &ran, &orders), prepared(t, newHostKey(t), &ran, &orders)
	ran = append(ran, app.setupCommands("/api/nas"))
	app.connects("/api/nas", `{"kind":"docker","code":"`+first+`"}`, 1)
	ran = append(ran, app.setupCommands("/api/nas/1/control"))
	app.expect(http.StatusNoContent, app.send("PUT", "/api/nas/1/control", "{}"))

	const restart = `{"kind":"container","name":"web","action":"reboot"}`
	form := func(code string, server int) string {
		return fmt.Sprintf(`{"kind":"docker","code":%q,"server":%d}`, code, server)
	}
	app.connects("/api/nas", form(first, 1), 1)
	app.expect(http.StatusNoContent, app.send("POST", "/api/nas/1/power", restart))
	app.connects("/api/nas", form(second, 1), 1)
	app.expect(http.StatusConflict, app.send("POST", "/api/nas/1/power", restart))
	app.expect(http.StatusNotFound, app.send("POST", "/api/nas", form(first, 4)))
	app.expect(http.StatusNotFound, app.send("POST", "/api/nas", `{"kind":"nas","code":"`+first+`","server":1}`))
	app.connects("/api/nas", `{"kind":"docker","code":"`+first+`"}`, 2)
	app.expect(http.StatusConflict, app.send("POST", "/api/nas", form(second, 2)))
	if servers, err := app.store.NASServers(); err != nil || len(servers) != 2 {
		t.Errorf("servers = %+v, %v", servers, err)
	}
}

func TestNASLogs(t *testing.T) {
	app := newApp(t)
	defer app.monitor.Close()
	app.setUp()
	var ran []string
	code := prepared(t, newHostKey(t), &ran, new([]string))
	ran = append(ran, app.setupCommands("/api/nas"))
	app.expect(http.StatusNotFound, app.send("GET", "/api/nas/0/log", ""))
	app.connects("/api/nas", `{"kind":"nas","code":"`+code+`"}`, 0)
	for _, path := range []string{"/api/nas/0/log?level=3&limit=-5&search=%25", "/api/nas/0/log?before=nonsense", "/api/nas/0/stops"} {
		response := app.send("GET", path, "")
		app.expect(http.StatusOK, response)
		if body := strings.TrimSpace(response.Body.String()); body != "[]" {
			t.Errorf("%s = %s, want an empty list", path, body)
		}
	}
}
