package server

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/Mati-l33t/magirack/internal/certificate"
)

const consoleToken = "magirack-console@pve!console"

// consoleServer knows a container with the ID 101 and the virtual machines 100
// and 102. It refuses the ticket of 102, like an old version of Proxmox. What
// arrives at a console is sent to received, and every message is answered.
func consoleServer(t *testing.T, received chan<- string) *httptest.Server {
	t.Helper()
	answers := map[string]string{
		"/cluster/status":            `[{"type":"node","name":"pve","local":1,"online":1}]`,
		"/nodes/pve/status":          `{"cpu":0.1,"pveversion":"pve-manager/9.1.4/x"}`,
		"/access/permissions":        `{"/vms":{"VM.Console":1}}`,
		"/nodes/pve/qemu/100/config": `{"vga":"virtio,memory=64"}`,
		"/nodes/pve/qemu/102/config": `{}`,
		"/cluster/resources": `[{"type":"lxc","vmid":101,"node":"pve","status":"running","name":"web"},
			{"type":"qemu","vmid":100,"node":"pve","status":"running","name":"desktop"},
			{"type":"qemu","vmid":102,"node":"pve","status":"running","name":"old"}]`,
		"/nodes/pve/lxc/101/termproxy": `{"user":"` + consoleToken + `","ticket":"PVEVNC:1::a+b/==","port":"5901"}`,
		"/nodes/pve/qemu/100/vncproxy": `{"user":"` + consoleToken + `","ticket":"password:PVEVNC:1::c","password":"password","port":5902}`,
		"/nodes/pve/qemu/102/vncproxy": `{"user":"` + consoleToken + `","ticket":"PVEVNC:1::d","port":5903}`,
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/api2/json")
		console := strings.HasSuffix(path, "proxy") || strings.HasSuffix(path, "/vncwebsocket")
		if console && r.Header.Get("Authorization") != "PVEAPIToken="+consoleToken+"=secret" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if !strings.HasSuffix(path, "/vncwebsocket") {
			answer, ok := answers[path]
			if !ok {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			io.WriteString(w, `{"data":`+answer+`}`)
			return
		}
		terminal := strings.Contains(path, "/lxc/")
		ticket := r.URL.Query().Get("port") + " " + r.URL.Query().Get("vncticket")
		if ticket != "5901 PVEVNC:1::a+b/==" && ticket != "5902 password:PVEVNC:1::c" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		connection, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{"binary"}})
		if err != nil {
			return
		}
		defer connection.CloseNow()
		for first := true; ; first = false {
			_, message, err := connection.Read(context.Background())
			if err != nil {
				received <- "closed"
				return
			}
			received <- string(message)
			answer := "output"
			if terminal && first {
				answer = "OK"
			}
			if connection.Write(context.Background(), websocket.MessageBinary, []byte(answer)) != nil {
				return
			}
		}
	}))
	t.Cleanup(server.Close)
	return server
}

type consoleTest struct {
	*app
	address  string
	received chan string
}

func newConsoleTest(t *testing.T) consoleTest {
	t.Helper()
	received := make(chan string, 16)
	host := consoleServer(t, received)
	app := newApp(t)
	app.setUp()
	app.enableTwoFactor()
	form := fmt.Sprintf(`{"address":%q,"tokenId":"magirack@pve!monitor","secret":"other","fingerprint":%q}`,
		host.URL, certificate.Fingerprint(host.Certificate()))
	app.expect(http.StatusNoContent, app.send("POST", "/api/proxmox", form))
	website := httptest.NewServer(app.handler)
	t.Cleanup(website.Close)
	return consoleTest{app, website.URL, received}
}

func (c consoleTest) allow() {
	c.t.Helper()
	code := base64.StdEncoding.EncodeToString([]byte(`{"full-tokenid":"` + consoleToken + `","value":"secret"}`))
	c.expect(http.StatusNoContent, c.send("PUT", "/api/proxmox/1/consoles", `{"code":"`+code+`"}`))
}

func (c consoleTest) dial(guest int, origin string) (*websocket.Conn, *http.Response, error) {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	header := http.Header{}
	if c.cookie != nil {
		header.Set("Cookie", c.cookie.String())
	}
	protocols := []string{socketProtocol, cmp.Or(c.key, "none")}
	if origin != "" {
		header.Set("Origin", origin)
	}
	connection, response, err := websocket.Dial(ctx, fmt.Sprintf("%s/api/guests/1.%d/console", c.address, guest), &websocket.DialOptions{HTTPHeader: header, Subprotocols: protocols})
	if err == nil {
		c.t.Cleanup(func() { connection.CloseNow() })
	}
	return connection, response, err
}

// open waits until the monitor has seen the guests.
func (c consoleTest) open(guest int) (*websocket.Conn, consoleGreeting) {
	c.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		connection, _, err := c.dial(guest, "")
		if err != nil {
			c.t.Fatal(err)
		}
		var greeting consoleGreeting
		if err := json.Unmarshal(c.read(connection), &greeting); err != nil {
			c.t.Fatal(err)
		}
		if greeting.Error != "Proxmox did not open the console." || time.Now().After(deadline) {
			return connection, greeting
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (c consoleTest) read(connection *websocket.Conn) []byte {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, message, err := connection.Read(ctx)
	if err != nil {
		c.t.Fatal(err)
	}
	return message
}

func (c consoleTest) write(connection *websocket.Conn, kind websocket.MessageType, message string) {
	c.t.Helper()
	if err := connection.Write(context.Background(), kind, []byte(message)); err != nil {
		c.t.Fatal(err)
	}
}

func (c consoleTest) expectReceived(want string) {
	c.t.Helper()
	select {
	case message := <-c.received:
		if message != want {
			c.t.Errorf("Proxmox received %q, want %q", message, want)
		}
	case <-time.After(5 * time.Second):
		c.t.Fatalf("Proxmox did not receive %q", want)
	}
}

func TestTerminal(t *testing.T) {
	test := newConsoleTest(t)
	test.allow()
	browser, greeting := test.open(101)
	if !greeting.Terminal || greeting.Error != "" || greeting.Password != "" {
		t.Fatalf("greeting = %+v", greeting)
	}
	test.expectReceived(consoleToken + ":PVEVNC:1::a+b/==\n")
	test.write(browser, websocket.MessageText, `{"columns":90,"rows":20}`)
	test.expectReceived("1:90:20:")
	test.write(browser, websocket.MessageBinary, "öl:\r")
	test.expectReceived("0:5:öl:\r")
	if output := test.read(browser); string(output) != "output" {
		t.Errorf("output = %q", output)
	}
	browser.CloseNow()
	test.expectReceived("closed")
}

func TestScreen(t *testing.T) {
	test := newConsoleTest(t)
	test.allow()
	browser, greeting := test.open(100)
	if greeting.Terminal || greeting.Error != "" || greeting.Password != "password" {
		t.Fatalf("greeting = %+v", greeting)
	}
	test.write(browser, websocket.MessageBinary, "RFB 003.008\n")
	test.expectReceived("RFB 003.008\n")
	if output := test.read(browser); string(output) != "output" {
		t.Errorf("output = %q", output)
	}

	if _, greeting := test.open(102); !strings.Contains(greeting.Error, "9.1 or newer") {
		t.Errorf("greeting for a refused ticket = %+v", greeting)
	}
	if _, greeting := test.open(999); !strings.Contains(greeting.Error, "does not exist") {
		t.Errorf("greeting for an unknown guest = %+v", greeting)
	}
}

func TestTurningConsolesOffClosesThem(t *testing.T) {
	test := newConsoleTest(t)
	if _, greeting := test.open(101); greeting.Error != "Consoles are turned off." {
		t.Errorf("greeting while consoles are off = %+v", greeting)
	}
	test.allow()
	browser, _ := test.open(101)
	test.expectReceived(consoleToken + ":PVEVNC:1::a+b/==\n")
	test.expect(http.StatusNoContent, test.send("DELETE", "/api/proxmox/1/consoles", ""))
	test.expectReceived("closed")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, _, err := browser.Read(ctx); err == nil || ctx.Err() != nil {
		t.Errorf("the browser is still connected: %v", err)
	}
	if _, greeting := test.open(101); greeting.Error != "Consoles are turned off." {
		t.Errorf("greeting after turning them off = %+v", greeting)
	}
}

func TestConsoleNeedsSessionAndOwnPage(t *testing.T) {
	test := newConsoleTest(t)
	test.allow()
	if _, response, err := test.dial(101, "https://other.example"); err == nil || response == nil || response.StatusCode != http.StatusForbidden {
		t.Errorf("another site could open a console: %v", err)
	}
	key := test.key
	test.key = ""
	if _, response, err := test.dial(101, ""); err == nil || response == nil || response.StatusCode != http.StatusUnauthorized {
		t.Errorf("a console opened with the cookie alone: %v", err)
	}
	test.key, test.cookie = key, nil
	if _, response, err := test.dial(101, ""); err == nil || response == nil || response.StatusCode != http.StatusUnauthorized {
		t.Errorf("a console opened without a session: %v", err)
	}
}
