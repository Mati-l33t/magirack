package server

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Mati-l33t/magirack/internal/alerts"
	"github.com/Mati-l33t/magirack/internal/auth"
	"github.com/Mati-l33t/magirack/internal/certificate"
	"github.com/Mati-l33t/magirack/internal/control"
	"github.com/Mati-l33t/magirack/internal/history"
	"github.com/Mati-l33t/magirack/internal/icons"
	"github.com/Mati-l33t/magirack/internal/images"
	"github.com/Mati-l33t/magirack/internal/logbook"
	"github.com/Mati-l33t/magirack/internal/monitor"
	"github.com/Mati-l33t/magirack/internal/registry"
	"github.com/Mati-l33t/magirack/internal/sensors"
	"github.com/Mati-l33t/magirack/internal/store"
	"github.com/Mati-l33t/magirack/internal/truenas/truenastest"
	"github.com/Mati-l33t/magirack/internal/update"
)

const password = "correct horse battery"

type app struct {
	t       *testing.T
	server  *Server
	handler http.Handler
	login   *auth.Auth
	store   *store.Store
	monitor *monitor.Service
	cookie  *http.Cookie
	key     string
}

func newApp(t *testing.T, proxies ...netip.Addr) *app {
	t.Helper()
	database, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	login := auth.New(database)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	files := fstest.MapFS{"index.html": {Data: []byte("app")}}
	library := icons.NewLibrary(database)
	sender, err := alerts.NewSender(database, log)
	if err != nil {
		t.Fatal(err)
	}
	watch, err := alerts.NewWatch(database, sender, log)
	if err != nil {
		t.Fatal(err)
	}
	recorder := history.NewRecorder(database, log)
	t.Cleanup(recorder.Close)
	book := logbook.New(database, log)
	power, err := logbook.NewPower(database, log)
	if err != nil {
		t.Fatal(err)
	}
	service, err := monitor.NewService(monitor.Devices{}, library, sensors.Reader{}, map[store.GuestKey]store.Profile{}, store.Signs{}, database, log, watch.Observe, recorder.Observe)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(service.Close)
	apps, err := images.NewChecker(registry.NewClient(), database, log)
	if err != nil {
		t.Fatal(err)
	}
	server := &Server{
		Auth: login, Monitor: service, Store: database, Icons: library,
		Updates: update.NewChecker(update.Version{0, 1, 0}, update.Paths{}, database, log), Images: apps,
		Files: files, Proxies: proxies, Log: log,
		Control: control.New(login, database, service, log),
		Alerts:  watch, Sender: sender, History: recorder, Logbook: book, FirewallLog: logbook.NewFirewall(database, power, log), Power: power,
	}
	return &app{t: t, server: server, handler: server.Handler(), login: login, store: database, monitor: service}
}

func (a *app) send(method, path, body string, headers ...string) *httptest.ResponseRecorder {
	a.t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	for index := 0; index < len(headers); index += 2 {
		request.Header.Set(headers[index], headers[index+1])
	}
	if a.cookie != nil {
		request.AddCookie(a.cookie)
	}
	request.Header.Set(keyHeader, a.key)
	recorder := httptest.NewRecorder()
	a.handler.ServeHTTP(recorder, request)
	for _, cookie := range recorder.Result().Cookies() {
		a.cookie = cookie
	}
	var session sessionKey
	if json.Unmarshal(recorder.Body.Bytes(), &session) == nil && session.Key != "" {
		a.key = session.Key
	}
	return recorder
}

func (a *app) expect(status int, response *httptest.ResponseRecorder) {
	a.t.Helper()
	if response.Code != status {
		a.t.Errorf("status = %d, want %d (%s)", response.Code, status, strings.TrimSpace(response.Body.String()))
	}
}

func (a *app) setupCode() string {
	a.t.Helper()
	code, err := a.login.SetupCode()
	if err != nil {
		a.t.Fatal(err)
	}
	return code
}

func (a *app) setUp() {
	a.t.Helper()
	a.expect(200, a.send("POST", "/api/setup", `{"code":"`+a.setupCode()+`","password":"`+password+`"}`))
}

func TestDataNeedsSession(t *testing.T) {
	paths := []string{
		"/api/live", "/api/hosts/1.pve/history?range=hour", "/api/guests/1.100", "/api/guests/1.100/history",
		"/api/guests/1.100/tasks", "/api/hosts/1.pve/tasks/UPID:a/log", "/api/hosts/1.pve/backups", "/api/hosts/1.pve/updates",
		"/api/hosts/1.pve/system", "/api/hosts/1.pve/tasks", "/api/hosts/1.pve/journal",
		"/api/alerts", "/api/alerts/settings", "/api/history?device=nas&range=day", "/api/history/moments?from=0&step=60&count=1", "/api/history/size",
		"/api/nas", "/api/nas/0/log", "/api/nas/0/stops", "/api/nas/0/control", "/api/nas/0/apps/web/log",
		"/api/firewall/reports", "/api/firewall/packets", "/api/firewall/packets/totals", "/api/firewall/log",
		"/api/ups", "/api/ups/cuts", "/api/images", "/api/proxies",
		"/api/proxmox", "/api/proxmox/1/control", "/api/proxmox/1/consoles", "/api/icons?search=a", "/api/icons/a",
	}
	app := newApp(t)
	for _, path := range paths {
		app.expect(401, app.send("GET", path, ""))
	}
	app.setUp()
	app.expect(200, app.send("GET", "/api/proxmox", ""))

	// Browsers send the cookie to other apps on the same computer as well.
	session, key := app.cookie, app.key
	app.key = ""
	for _, path := range paths {
		if path != "/api/icons/a" {
			app.expect(401, app.send("GET", path, ""))
		}
	}
	app.expect(404, app.send("GET", "/api/icons/a", ""))
	app.key = key

	app.expect(204, app.send("POST", "/api/logout", ""))
	app.cookie = session
	for _, path := range paths {
		app.expect(401, app.send("GET", path, ""))
	}
}

func TestSetup(t *testing.T) {
	app := newApp(t)
	app.expect(403, app.send("POST", "/api/setup", `{"code":"AAAA-AAAA-AAAA","password":"`+password+`"}`))
	app.expect(400, app.send("POST", "/api/setup", `{"code":"`+app.setupCode()+`","password":"short"}`))
	app.setUp()
	if !app.cookie.HttpOnly || app.cookie.SameSite != http.SameSiteStrictMode || app.cookie.Secure {
		t.Errorf("cookie = %+v", app.cookie)
	}
	app.expect(409, app.send("POST", "/api/setup", `{"code":"AAAA-AAAA-AAAA","password":"another password"}`))
}

func TestLoginPausesAfterFailures(t *testing.T) {
	app := newApp(t)
	app.setUp()
	for range 5 {
		app.expect(403, app.send("POST", "/api/login", `{"password":"wrong"}`))
	}
	response := app.send("POST", "/api/login", `{"password":"`+password+`"}`)
	app.expect(429, response)
	if response.Header().Get("Retry-After") == "" {
		t.Error("Retry-After is missing")
	}
}

func TestOtherSitesCannotSendRequests(t *testing.T) {
	app := newApp(t)
	app.setUp()
	app.expect(403, app.send("POST", "/api/logout", "", "Origin", "https://evil.example"))
	app.expect(204, app.send("POST", "/api/logout", "", "Origin", "http://example.com"))
}

func TestForwardedHeadersNeedTrustedProxy(t *testing.T) {
	forwarded := []string{"X-Forwarded-Proto", "https", "X-Forwarded-For", "203.0.113.9"}
	login := `{"password":"` + password + `"}`

	direct := newApp(t)
	direct.setUp()
	direct.expect(200, direct.send("POST", "/api/login", login, forwarded...))
	if direct.cookie.Secure {
		t.Error("an unknown client could claim to use HTTPS")
	}

	// httptest requests come from this address.
	proxied := newApp(t, netip.MustParseAddr("192.0.2.1"))
	proxied.setUp()
	proxied.expect(200, proxied.send("POST", "/api/login", login, forwarded...))
	if !proxied.cookie.Secure {
		t.Error("the cookie is not marked as secure behind an HTTPS proxy")
	}
	for range 6 {
		proxied.send("POST", "/api/login", `{"password":"wrong"}`, forwarded...)
	}
	proxied.expect(429, proxied.send("POST", "/api/login", login, forwarded...))
	proxied.expect(200, proxied.send("POST", "/api/login", login, "X-Forwarded-For", "203.0.113.10"))
}

func TestTrustProxyInBrowser(t *testing.T) {
	app := newApp(t)
	app.setUp()
	info := func(want string, headers ...string) {
		t.Helper()
		if body := strings.TrimSpace(app.send("GET", "/api/proxies", "", headers...).Body.String()); body != want {
			t.Errorf("proxies = %s, want %s", body, want)
		}
	}
	forwarded := []string{"X-Forwarded-Proto", "https", "X-Forwarded-For", "203.0.113.9"}
	info(`{"saved":[]}`)
	app.expect(409, app.send("POST", "/api/proxies", ""))
	app.expect(409, app.send("POST", "/api/proxies", "", "X-Forwarded-For", "nonsense"))
	info(`{"saved":[],"unknown":"192.0.2.1"}`, forwarded...)
	app.expect(204, app.send("POST", "/api/proxies", "", forwarded...))
	if !app.cookie.Secure || app.cookie.Value == "" {
		t.Error("the cookie is not marked as secure after trusting an HTTPS proxy")
	}
	info(`{"saved":["192.0.2.1"]}`, forwarded...)

	// Visitors have addresses of their own now, also after a restart.
	app.server.proxies.list = nil
	if err := app.server.LoadProxies(); err != nil {
		t.Fatal(err)
	}
	for range 6 {
		app.send("POST", "/api/login", `{"password":"wrong"}`, forwarded...)
	}
	login := `{"password":"` + password + `"}`
	app.expect(429, app.send("POST", "/api/login", login, forwarded...))
	app.expect(200, app.send("POST", "/api/login", login, "X-Forwarded-For", "203.0.113.10"))

	app.expect(204, app.send("DELETE", "/api/proxies/192.0.2.1", ""))
	info(`{"saved":[],"unknown":"192.0.2.1"}`, forwarded...)
}

func TestHeaders(t *testing.T) {
	response := newApp(t).send("GET", "/", "")
	for _, name := range []string{"Content-Security-Policy", "X-Content-Type-Options", "X-Frame-Options", "Referrer-Policy"} {
		if response.Header().Get(name) == "" {
			t.Errorf("%s is missing", name)
		}
	}
}

func TestProfileRules(t *testing.T) {
	app := newApp(t)
	app.setUp()
	app.expect(404, app.send("PUT", "/api/guests/1.100/profile", `{"name":"Media"}`))
	_, code := fakeProxmox(t, "pve")
	app.expect(204, app.send("POST", "/api/proxmox", `{"code":"`+code+`"}`))
	profile := func(link string) string { return `{"name":"Media","apps":[{"name":"Player","url":"` + link + `"}]}` }
	app.expect(204, app.send("PUT", "/api/guests/1.100/profile", profile("http://192.0.2.5:8096/web")))
	for _, link := range []string{"javascript:alert(1)", "data:text/html,x", "//192.0.2.5", "192.0.2.5:8096", ""} {
		app.expect(400, app.send("PUT", "/api/guests/1.100/profile", profile(link)))
	}
	longest := `{"name":"Player","url":"http://192.0.2.5/` + strings.Repeat("x", maxLinkLength-20) + `"}`
	app.expect(204, app.send("PUT", "/api/guests/1.100/profile", `{"apps":[`+strings.Repeat(longest+",", maxApps-1)+longest+`]}`))
}

func TestUploadedIcons(t *testing.T) {
	app := newApp(t)
	app.setUp()
	app.expect(415, app.send("POST", "/api/icons", "<html><svg/></html>"))
	app.expect(415, app.send("POST", "/api/icons", `<svg xmlns="http://www.w3.org/2000/svg"><g id="a"><use href="#a"/></g></svg>`))
	response := app.send("POST", "/api/icons", `<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)
	app.expect(200, response)
	var uploaded struct{ ID string }
	if err := json.Unmarshal(response.Body.Bytes(), &uploaded); err != nil {
		t.Fatal(err)
	}
	icon := app.send("GET", "/api/icons/"+uploaded.ID, "")
	app.expect(200, icon)
	if policy := icon.Header().Get("Content-Security-Policy"); !strings.Contains(policy, "sandbox") {
		t.Errorf("an uploaded SVG could run scripts, policy = %q", policy)
	}
	app.expect(413, app.send("POST", "/api/icons", strings.Repeat("x", icons.MaxUploadSize+1)))
}

func TestChangePassword(t *testing.T) {
	app := newApp(t)
	app.setUp()
	first := app.cookie
	app.expect(200, app.send("POST", "/api/login", `{"password":"`+password+`"}`))
	app.expect(403, app.send("POST", "/api/password", `{"current":"wrong","next":"a new password"}`))
	app.expect(400, app.send("POST", "/api/password", `{"current":"`+password+`","next":"short"}`))
	app.expect(204, app.send("POST", "/api/password", `{"current":"`+password+`","next":"a new password"}`))
	app.expect(200, app.send("GET", "/api/proxmox", ""))
	app.cookie = first
	app.expect(401, app.send("GET", "/api/proxmox", ""))
	app.expect(200, app.send("POST", "/api/login", `{"password":"a new password"}`))
}

// fakeProxmox answers only what a connection test asks for.
func fakeProxmox(t *testing.T, name string) (address, code string) {
	t.Helper()
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "PVEAPIToken=magirack@pve!monitor=secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api2/json/cluster/status":
			w.Write([]byte(`{"data":[{"type":"node","name":"` + name + `","local":1}]}`))
		case "/api2/json/nodes/" + name + "/certificates/info":
			w.Write([]byte(`{"data":[{"filename":"pve-root-ca.pem","fingerprint":"root of ` + name + `"}]}`))
		case "/api2/json/access/permissions":
			w.Write([]byte(`{"data":{"/vms":{"VM.PowerMgmt":1}}}`))
		case "/api2/json/nodes/" + name + "/status":
			w.Write([]byte(`{"data":{}}`))
		default:
			w.Write([]byte(`{"data":[]}`))
		}
	}))
	t.Cleanup(server.Close)
	server.Config.ErrorLog = slog.NewLogLogger(slog.DiscardHandler, slog.LevelError)
	code = server.URL + "|sha256 Fingerprint=" + certificate.Fingerprint(server.Certificate()) +
		`|{"full-tokenid":"magirack@pve!monitor","info":{"privsep":"1"},"value":"secret"}`
	return server.URL, base64.StdEncoding.EncodeToString([]byte(code))
}

// connected lists the numbers and names of the connected servers.
func (a *app) connected() string {
	a.t.Helper()
	response := a.send("GET", "/api/proxmox", "")
	a.expect(200, response)
	if strings.Contains(response.Body.String(), "secret") {
		a.t.Errorf("the secret left the server: %s", response.Body)
	}
	var list []connectionInfo
	if err := json.Unmarshal(response.Body.Bytes(), &list); err != nil {
		a.t.Fatal(err)
	}
	var names []string
	for _, entry := range list {
		for _, host := range entry.Hosts {
			names = append(names, host.ID)
		}
	}
	return strings.Join(names, " ")
}

func (a *app) expectConnected(want string) {
	a.t.Helper()
	if got := a.connected(); got != want {
		a.t.Errorf("connected = %q, want %q", got, want)
	}
}

func TestSeveralServers(t *testing.T) {
	app := newApp(t)
	app.setUp()
	_, first := fakeProxmox(t, "pve")
	_, again := fakeProxmox(t, "pve")
	_, second := fakeProxmox(t, "tower")
	form := func(code string) string { return `{"code":"` + code + `"}` }
	app.expect(400, app.send("POST", "/api/proxmox", form(first[:40])))
	app.expect(204, app.send("POST", "/api/proxmox", form(first)))
	app.expect(400, app.send("POST", "/api/proxmox", form(first)))
	// The same server at another address.
	app.expect(400, app.send("POST", "/api/proxmox", form(again)))
	app.expect(204, app.send("POST", "/api/proxmox", form(second)))
	app.expectConnected("1.pve 2.tower")
	app.expect(400, app.send("PUT", "/api/proxmox/2", form(first)))
	app.expect(404, app.send("PUT", "/api/proxmox/3", form(first)))

	// The same number on both servers belongs to different guests.
	app.expect(204, app.send("PUT", "/api/guests/1.100/profile", `{"name":"one"}`))
	app.expect(204, app.send("PUT", "/api/guests/2.100/profile", `{"name":"two"}`))
	app.expect(404, app.send("PUT", "/api/guests/3.100/profile", `{"name":"three"}`))
	profiles, err := app.store.Profiles()
	if err != nil || profiles[store.GuestKey{Server: 1, Guest: 100}].Name != "one" || profiles[store.GuestKey{Server: 2, Guest: 100}].Name != "two" {
		t.Errorf("profiles = %+v, %v", profiles, err)
	}

	// A new key keeps what the owner allows, and another server does not.
	app.enableTwoFactor()
	token := base64.StdEncoding.EncodeToString([]byte(`{"full-tokenid":"magirack@pve!monitor","value":"secret"}`))
	app.expect(204, app.send("PUT", "/api/proxmox/1/control", form(token)))
	allowed := func(server, want string) {
		t.Helper()
		if body := app.send("GET", "/api/proxmox/"+server+"/control", "").Body.String(); !strings.Contains(body, `"enabled":`+want) {
			t.Errorf("control of %s = %s", server, body)
		}
	}
	allowed("2", "false")
	app.expect(204, app.send("PUT", "/api/proxmox/1", form(again)))
	allowed("1", "true")
	// Another certificate could belong to somebody who only claims to be this server.
	servers, err := app.store.ProxmoxServers()
	if err != nil {
		t.Fatal(err)
	}
	servers[0].Connection.Fingerprint = strings.Repeat("AB:", 31) + "AB"
	servers[0].Members = nil
	if _, err := app.store.SaveProxmoxServer(servers[0]); err != nil {
		t.Fatal(err)
	}
	app.expect(204, app.send("PUT", "/api/proxmox/1", form(again)))
	allowed("1", "false")

	// A server that comes back gets its number, and with it its names.
	app.expect(204, app.send("DELETE", "/api/proxmox/1", ""))
	app.expectConnected("2.tower")
	app.expect(404, app.send("GET", "/api/hosts/1.pve/history?range=hour", ""))
	_, third := fakeProxmox(t, "attic")
	app.expect(204, app.send("POST", "/api/proxmox", form(third)))
	app.expect(204, app.send("POST", "/api/proxmox", form(first)))
	app.expectConnected("1.pve 2.tower 3.attic")
	allowed("1", "false")
	app.expect(204, app.send("PUT", "/api/proxmox/2/control", form(token)))
	_, fourth := fakeProxmox(t, "cellar")
	app.expect(204, app.send("PUT", "/api/proxmox/2", form(fourth)))
	allowed("2", "false")
}

func TestConnectByHandAsksAboutTheCertificate(t *testing.T) {
	app := newApp(t)
	app.setUp()
	address, _ := fakeProxmox(t, "pve")
	form := func(secret, fingerprint string) string {
		return `{"address":"` + address + `","tokenId":"magirack@pve!monitor","secret":"` + secret + `","fingerprint":"` + fingerprint + `"}`
	}
	response := app.send("POST", "/api/proxmox", form("secret", ""))
	app.expect(409, response)
	var question certificateQuestion
	if err := json.Unmarshal(response.Body.Bytes(), &question); err != nil {
		t.Fatal(err)
	}
	app.expect(502, app.send("POST", "/api/proxmox", form("wrong", question.Fingerprint)))
	app.expect(204, app.send("POST", "/api/proxmox", form("secret", question.Fingerprint)))
}

func TestTrueNASConnection(t *testing.T) {
	server := truenastest.Start(truenastest.Answers())
	defer server.Close()
	app := newApp(t)
	defer app.monitor.Close()
	app.expect(http.StatusUnauthorized, app.send("POST", "/api/nas/truenas", "{}"))
	app.setUp()

	form := func(key, fingerprint string) string {
		return fmt.Sprintf(`{"address":%q,"user":%q,"key":%q,"fingerprint":%q}`, server.URL, truenastest.User, key, fingerprint)
	}
	app.expect(http.StatusBadRequest, app.send("POST", "/api/nas/truenas", `{"code":"nonsense"}`))
	app.expect(http.StatusBadRequest, app.send("POST", "/api/nas/truenas", `{"address":"http://192.0.2.20","user":"a","key":"b"}`))
	app.expect(http.StatusBadGateway, app.send("POST", "/api/nas/truenas", form("2-wrong", server.Fingerprint())))
	response := app.send("POST", "/api/nas/truenas", form(truenastest.Key, ""))
	app.expect(http.StatusConflict, response)
	if !strings.Contains(response.Body.String(), server.Fingerprint()) {
		t.Errorf("question = %s, want the fingerprint of the certificate", response.Body)
	}
	if server.Params("auth.login_ex") != "" && strings.Contains(server.Params("auth.login_ex"), truenastest.Key) {
		t.Error("the key was sent before the owner had checked the certificate")
	}

	code := base64.StdEncoding.EncodeToString(fmt.Appendf(nil, `%s|sha256 Fingerprint=%s|{"username":%q,"key":%q}`,
		server.URL, server.Fingerprint(), truenastest.User, truenastest.Key))
	app.connects("/api/nas/truenas", `{"code":"`+code+`"}`, 0)
	response = app.send("GET", "/api/nas", "")
	var info struct {
		Servers []struct {
			TrueNAS      bool
			System, User string
		}
	}
	if err := json.Unmarshal(response.Body.Bytes(), &info); err != nil {
		t.Fatal(err)
	}
	if len(info.Servers) != 1 || !info.Servers[0].TrueNAS || info.Servers[0].System != "TrueNAS" || info.Servers[0].User != truenastest.User || strings.Contains(response.Body.String(), truenastest.Key) {
		t.Errorf("got %s, want the connection without its key", response.Body)
	}
	if devices, err := SavedNAS(app.store); err != nil || len(devices) != 1 || devices[0].Client.System() != "TrueNAS" {
		t.Errorf("after a restart: %v, %v", devices, err)
	}
	control := `{"code":"` + base64.StdEncoding.EncodeToString(fmt.Appendf(nil, `{"username":%q,"key":%q}`, truenastest.ControlUser, truenastest.ControlKey)) + `"}`
	app.expect(http.StatusConflict, app.send("PUT", "/api/nas/0/control", control))

	app.expect(http.StatusNoContent, app.send("DELETE", "/api/nas/0", ""))
	if devices, err := SavedNAS(app.store); err != nil || len(devices) != 0 {
		t.Errorf("after disconnecting: %v, %v", devices, err)
	}
}

func TestTrueNASControl(t *testing.T) {
	server := truenastest.Start(truenastest.Answers())
	defer server.Close()
	app := newApp(t)
	defer app.monitor.Close()
	app.setUp()
	code := func(prefix, user, key string) string {
		return `{"code":"` + base64.StdEncoding.EncodeToString(fmt.Appendf(nil, `%s{"username":%q,"key":%q}`, prefix, user, key)) + `"}`
	}
	reading := code(server.URL+"|sha256 Fingerprint="+server.Fingerprint()+"|", truenastest.User, truenastest.Key)
	app.connects("/api/nas/truenas", reading, 0)
	app.enableTwoFactor()
	const stop = `{"kind":"container","name":"jellyfin","action":"shutdown"}`
	app.expect(http.StatusConflict, app.send("POST", "/api/nas/0/power", stop))

	app.expect(http.StatusBadRequest, app.send("PUT", "/api/nas/0/control", `{"code":""}`))
	app.expect(http.StatusBadGateway, app.send("PUT", "/api/nas/0/control", code("", truenastest.ControlUser, "3-wrong")))
	server.Set("auth.me", `{"privilege":{"roles":{"$set":["READONLY_ADMIN"]}}}`)
	app.expect(http.StatusBadGateway, app.send("PUT", "/api/nas/0/control", code("", truenastest.User, truenastest.Key)))
	server.Set("auth.me", truenastest.Answers()["auth.me"])
	app.expect(http.StatusNoContent, app.send("PUT", "/api/nas/0/control", code("", truenastest.ControlUser, truenastest.ControlKey)))
	if body := app.send("GET", "/api/nas/0/control", "").Body.String(); !strings.Contains(body, `"enabled":true`) || strings.Contains(body, truenastest.ControlKey) {
		t.Errorf("control = %s, want it on and without the key", body)
	}
	app.waitForNAS(0)
	app.expect(http.StatusNoContent, app.send("POST", "/api/nas/0/power", stop))
	if got := server.Params("app.stop"); got != `["jellyfin"]` {
		t.Errorf("stopped %s", got)
	}

	response := app.send("GET", "/api/nas/0/apps/jellyfin/log?level=3", "")
	app.expect(http.StatusOK, response)
	if body := response.Body.String(); !strings.Contains(body, "no database") || strings.Contains(body, "Starting up") {
		t.Errorf("errors in the log = %s", body)
	}

	// The same server with a new key keeps the right to control.
	app.connects("/api/nas/truenas", reading, 0)
	if body := app.send("GET", "/api/nas/0/control", "").Body.String(); !strings.Contains(body, `"enabled":true`) {
		t.Errorf("control after a new key = %s", body)
	}
	app.expect(http.StatusNoContent, app.send("DELETE", "/api/nas/0", ""))
	app.connects("/api/nas/truenas", reading, 0)
	if body := app.send("GET", "/api/nas/0/control", "").Body.String(); !strings.Contains(body, `"enabled":false`) {
		t.Errorf("control after disconnecting = %s", body)
	}
	app.expect(http.StatusConflict, app.send("POST", "/api/nas/0/power", stop))
}

func TestMovedTrueNAS(t *testing.T) {
	first, second := truenastest.Start(truenastest.Answers()), truenastest.Start(truenastest.Answers())
	defer first.Close()
	defer second.Close()
	app := newApp(t)
	defer app.monitor.Close()
	app.setUp()
	app.enableTwoFactor()
	form := func(url, fingerprint, place string) string {
		return fmt.Sprintf(`{"address":%q,"user":%q,"key":%q,"fingerprint":%q%s}`, url, truenastest.User, truenastest.Key, fingerprint, place)
	}
	control := `{"code":"` + base64.StdEncoding.EncodeToString(fmt.Appendf(nil, `{"username":%q,"key":%q}`, truenastest.ControlUser, truenastest.ControlKey)) + `"}`
	controlled := func(want bool) {
		t.Helper()
		if body := app.send("GET", "/api/nas/0/control", "").Body.String(); strings.Contains(body, `"enabled":true`) != want {
			t.Errorf("control = %s, want %v", body, want)
		}
	}
	app.expect(http.StatusNotFound, app.send("POST", "/api/nas/truenas", form(first.URL, first.Fingerprint(), `,"server":0`)))
	app.connects("/api/nas/truenas", form(first.URL, first.Fingerprint(), ""), 0)
	app.expect(http.StatusNoContent, app.send("PUT", "/api/nas/0/control", control))
	app.connects("/api/nas/truenas", form(first.URL, first.Fingerprint(), `,"server":0`), 0)
	controlled(true)

	// The test servers share their certificate, so this is the same server at another address.
	app.connects("/api/nas/truenas", form(second.URL, second.Fingerprint(), `,"server":0`), 0)
	controlled(true)
	if servers, err := app.store.NASServers(); err != nil || len(servers) != 1 || servers[0].Connection.TrueNAS.URL != second.URL {
		t.Errorf("servers = %+v, %v", servers, err)
	}
	app.connects("/api/nas/truenas", form(first.URL, first.Fingerprint(), ""), 1)
	app.expect(http.StatusConflict, app.send("POST", "/api/nas/truenas", form(first.URL, first.Fingerprint(), `,"server":0`)))

	// Behind another certificate can be another server, which must not get the key for control.
	app.expect(http.StatusNoContent, app.send("DELETE", "/api/nas/1", ""))
	for name, next := range map[string]struct{ url, place string }{
		"another address":  {first.URL, `,"server":0`},
		"the same address": {second.URL, `,"server":0`},
		"added once more":  {second.URL, ""},
	} {
		app.connects("/api/nas/truenas", form(second.URL, second.Fingerprint(), `,"server":0`), 0)
		app.expect(http.StatusNoContent, app.send("PUT", "/api/nas/0/control", control))
		servers, err := app.store.NASServers()
		if err != nil {
			t.Fatal(err)
		}
		before := servers[0].Connection
		before.TrueNAS.Fingerprint = strings.TrimSuffix(strings.Repeat("AB:", 32), ":")
		if err := app.store.MoveNAS(0, before); err != nil {
			t.Fatal(err)
		}
		app.connects("/api/nas/truenas", form(next.url, first.Fingerprint(), next.place), 0)
		if servers, err := app.store.NASServers(); err != nil || servers[0].Control.TrueNAS != nil {
			t.Errorf("%s: the key for control is still there", name)
		}
		controlled(false)
	}
}

// waitForNAS returns after the first report.
func (a *app) waitForNAS(id int) {
	a.t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if nas := a.monitor.NAS(id); nas != nil && nas.Name != "" {
			return
		}
	}
	a.t.Fatal("the NAS sent no report")
}

func TestImageUpdates(t *testing.T) {
	app := newApp(t)
	app.setUp()
	app.expect(http.StatusNoContent, app.send("PUT", "/api/images", `{"automatic":false}`))
	app.expect(http.StatusNoContent, app.send("POST", "/api/images/check", ""))
	response := app.send("GET", "/api/images", "")
	app.expect(http.StatusOK, response)
	want := `{"automatic":false,"checking":false,"images":0,"checkedAt":null,"private":[],"silent":[]}`
	if got := strings.TrimSpace(response.Body.String()); got != want {
		t.Errorf("status = %s", got)
	}
}
