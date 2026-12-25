package server

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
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

func TestDockerServers(t *testing.T) {
	app := newApp(t)
	defer app.monitor.Close()
	app.expect(http.StatusUnauthorized, app.send("GET", "/api/dockers", ""))
	app.setUp()
	commands := func(path string) string {
		response := app.send("GET", path, "")
		app.expect(http.StatusOK, response)
		var info struct{ Commands string }
		if err := json.Unmarshal(response.Body.Bytes(), &info); err != nil {
			t.Fatal(err)
		}
		if info.Commands == "" || strings.Contains(response.Body.String(), "PRIVATE KEY") {
			t.Fatalf("%s: no commands, or the private key left the server", path)
		}
		return info.Commands
	}

	var ran, orders []string
	host := newHostKey(t)
	connect := `{"code":"` + prepared(t, host, &ran, &orders) + `"}`
	copied := `{"code":"` + prepared(t, host, &ran, &orders) + `"}`
	app.expect(http.StatusBadRequest, app.send("POST", "/api/dockers", `{"code":"nonsense"}`))
	app.expect(http.StatusBadGateway, app.send("POST", "/api/dockers", connect))
	ran = append(ran, commands("/api/dockers"))
	for range 2 {
		response := app.send("POST", "/api/dockers", connect)
		app.expect(http.StatusOK, response)
		if body := strings.TrimSpace(response.Body.String()); body != `{"id":1}` {
			t.Errorf("answer = %s, want the same server again", body)
		}
	}
	// A copy with the same host key must not take the place of the first one.
	for _, response := range []*httptest.ResponseRecorder{app.send("POST", "/api/dockers", copied), app.send("PUT", "/api/nas", copied)} {
		app.expect(http.StatusConflict, response)
		if !strings.Contains(response.Body.String(), "same SSH host key as crane") {
			t.Errorf("answer = %s", response.Body)
		}
	}
	// One server is either the NAS or a Docker server.
	app.expect(http.StatusConflict, app.send("PUT", "/api/nas", connect))

	app.expect(http.StatusOK, app.send("GET", "/api/dockers/1/control", ""))
	app.expect(http.StatusNotFound, app.send("GET", "/api/dockers/2/control", ""))
	const restart = `{"kind":"container","name":"web","action":"reboot"}`
	app.expect(http.StatusConflict, app.send("PUT", "/api/dockers/1/control", "{}"))
	app.enableTwoFactor()
	app.expect(http.StatusConflict, app.send("POST", "/api/dockers/1/power", restart))
	app.expect(http.StatusBadGateway, app.send("PUT", "/api/dockers/1/control", "{}"))
	control := commands("/api/dockers/1/control")
	ran = append(ran, control)
	app.expect(http.StatusNoContent, app.send("PUT", "/api/dockers/1/control", "{}"))
	app.expect(http.StatusNoContent, app.send("POST", "/api/dockers/1/power", restart))
	app.expect(http.StatusBadGateway, app.send("POST", "/api/dockers/1/power", `{"kind":"container","name":"web","action":"remove"}`))
	if len(orders) != 2 || orders[1] != restart {
		t.Errorf("orders = %q", orders)
	}

	app.expect(http.StatusNoContent, app.send("PUT", "/api/signs", `{"dockers":{"1":" Crane "}}`))
	app.expect(http.StatusNotFound, app.send("PUT", "/api/signs", `{"dockers":{"2":"Crane"}}`))
	if signs, err := app.store.Signs(); err != nil || signs.Dockers[1] != "Crane" {
		t.Errorf("signs = %+v, %v", signs, err)
	}

	// Turning it off makes the old key useless.
	app.expect(http.StatusNoContent, app.send("DELETE", "/api/dockers/1/control", ""))
	app.expect(http.StatusConflict, app.send("POST", "/api/dockers/1/power", restart))
	if commands("/api/dockers/1/control") == control {
		t.Error("the key for control is still the same")
	}

	reading := commands("/api/nas")
	app.expect(http.StatusNoContent, app.send("DELETE", "/api/nas", ""))
	if commands("/api/dockers") != reading {
		t.Error("the Docker server lost its key together with the NAS")
	}
	app.expect(http.StatusNoContent, app.send("DELETE", "/api/dockers/1", ""))
	app.expect(http.StatusNotFound, app.send("DELETE", "/api/dockers/1", ""))
	if commands("/api/dockers") == reading {
		t.Error("the key outlives the last server")
	}
	app.expect(http.StatusBadGateway, app.send("POST", "/api/dockers", connect))
	ran = []string{commands("/api/dockers")}
	app.expect(http.StatusNoContent, app.send("PUT", "/api/nas", connect))
	app.expect(http.StatusConflict, app.send("POST", "/api/dockers", connect))
	app.expect(http.StatusConflict, app.send("POST", "/api/dockers", copied))
}
