package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Mati-l33t/magirack/internal/websites"
)

func TestWebsites(t *testing.T) {
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/missing" {
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer page.Close()
	secured := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer secured.Close()
	app := newApp(t)
	defer app.monitor.Close()
	app.expect(http.StatusUnauthorized, app.send("GET", "/api/websites", ""))
	app.setUp()
	list := func() (sites []websites.Site) {
		response := app.send("GET", "/api/websites", "")
		app.expect(http.StatusOK, response)
		if err := json.Unmarshal(response.Body.Bytes(), &sites); err != nil || sites == nil {
			t.Fatalf("%s: %v", response.Body, err)
		}
		return sites
	}
	form := func(name, address string) string {
		text, _ := json.Marshal(map[string]string{"name": name, "address": address})
		return string(text)
	}
	if len(list()) != 0 {
		t.Error("there are websites in the beginning")
	}

	for address, status := range map[string]int{
		"": http.StatusBadRequest, "file:///etc/passwd": http.StatusBadRequest, "http://user:pass@example.com": http.StatusBadRequest,
		page.URL + "/missing": http.StatusBadGateway, "http://127.0.0.1:1": http.StatusBadGateway,
	} {
		app.expect(status, app.send("POST", "/api/websites", form("", address)))
	}
	app.expect(http.StatusBadRequest, app.send("POST", "/api/websites", form(strings.Repeat("a", 41), page.URL)))

	host := page.Listener.Addr().String()
	app.expect(http.StatusNoContent, app.send("POST", "/api/websites", form("", host)))
	app.expect(http.StatusNoContent, app.send("POST", "/api/websites", form(" Cloud ", secured.URL+"/?token=secret")))
	want := []websites.Site{{ID: 1, Name: host, URL: page.URL}, {ID: 2, Name: "Cloud", URL: secured.URL + "/?token=secret", OwnCertificate: true}}
	if got := list(); len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("list: %+v", got)
	}

	// A new name alone does not need an answer.
	page.Close()
	app.expect(http.StatusNoContent, app.send("PUT", "/api/websites/1", form("Photos", page.URL)))
	app.expect(http.StatusBadGateway, app.send("PUT", "/api/websites/1", form("Photos", page.URL+"/other")))
	app.expect(http.StatusNotFound, app.send("PUT", "/api/websites/7", form("Photos", page.URL)))
	app.expect(http.StatusNoContent, app.send("DELETE", "/api/websites/2", ""))
	app.expect(http.StatusNotFound, app.send("DELETE", "/api/websites/2", ""))
	app.expect(http.StatusNotFound, app.send("DELETE", "/api/websites/first", ""))
	app.expect(http.StatusNoContent, app.send("POST", "/api/websites", form("New", secured.URL)))
	// Numbers are not used again, because the history would continue with another website.
	if got := list(); len(got) != 2 || got[0].Name != "Photos" || got[1].ID != 3 {
		t.Errorf("after the changes: %+v", got)
	}
	if saved, err := SavedWebsites(app.store); err != nil || len(saved) != 2 {
		t.Errorf("after a restart: %+v, %v", saved, err)
	}
}

func TestWebsiteIcons(t *testing.T) {
	const drawing, other = "<svg xmlns='http://www.w3.org/2000/svg'/>", "<svg xmlns='http://www.w3.org/2000/svg' width='1'/>"
	shown := drawing
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/favicon.ico" {
			w.Write([]byte(shown))
		}
	}))
	defer page.Close()
	app := newApp(t)
	defer app.monitor.Close()
	app.setUp()
	site := func() websites.Site {
		t.Helper()
		saved, err := SavedWebsites(app.store)
		if err != nil || len(saved) != 1 {
			t.Fatalf("%+v, %v", saved, err)
		}
		return saved[0]
	}
	form := func(address, icon string) string {
		text, _ := json.Marshal(map[string]string{"name": "Cloud", "address": address, "icon": icon})
		return string(text)
	}
	content := func(id string) string { return app.send("GET", "/api/icons/"+id, "").Body.String() }

	app.expect(http.StatusNoContent, app.send("POST", "/api/websites", form(page.URL, "")))
	first := site()
	if first.Icon != "" || content(first.SiteIcon) != drawing {
		t.Errorf("after adding it: %+v", first)
	}

	// The website shows another one from now on.
	shown = other
	if err := app.server.renewWebsiteIcons(t.Context()); err != nil {
		t.Fatal(err)
	}
	second := site()
	if second.SiteIcon == first.SiteIcon || content(second.SiteIcon) != other {
		t.Errorf("a day later: %+v", second)
	}
	shown = "nothing"
	if err := app.server.renewWebsiteIcons(t.Context()); err != nil || site() != second {
		t.Errorf("without an icon: %+v, %v", site(), err)
	}

	response := app.send("POST", "/api/icons", "<svg xmlns='http://www.w3.org/2000/svg' height='1'/>")
	app.expect(http.StatusOK, response)
	var own struct{ ID string }
	if err := json.Unmarshal(response.Body.Bytes(), &own); err != nil {
		t.Fatal(err)
	}
	app.expect(http.StatusNotFound, app.send("PUT", "/api/websites/1", form(page.URL, "upload-missing")))
	app.expect(http.StatusNoContent, app.send("PUT", "/api/websites/1", form(page.URL, own.ID)))
	if got := site(); got.Icon != own.ID || got.SiteIcon != second.SiteIcon {
		t.Errorf("with an own icon: %+v", got)
	}
	app.expect(http.StatusNoContent, app.send("PUT", "/api/websites/1", form(page.URL, "")))
	if site() != second {
		t.Errorf("without the own icon: %+v", site())
	}
	// The icon of the page before does not stay with another address.
	app.expect(http.StatusNoContent, app.send("PUT", "/api/websites/1", form(page.URL+"/other", "")))
	if got := site(); got.SiteIcon != "" {
		t.Errorf("at another address: %+v", got)
	}
}
