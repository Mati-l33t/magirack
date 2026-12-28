package server

import (
	"regexp"
	"strings"
	"testing"
)

const viewPassword = "just looking around"

var wildcard = regexp.MustCompile(`\{\w+\}`)

func TestViewLogin(t *testing.T) {
	app := newApp(t)
	app.setUp()
	app.expect(403, app.send("PUT", "/api/view-login", `{"current":"wrong password","password":"`+viewPassword+`"}`))
	app.expect(400, app.send("PUT", "/api/view-login", `{"current":"`+password+`","password":"`+password+`"}`))
	app.expect(204, app.send("PUT", "/api/view-login", `{"current":"`+password+`","password":"`+viewPassword+`"}`))
	if state := app.send("GET", "/api/session", "").Body.String(); !strings.Contains(state, `"viewOnly":false`) {
		t.Errorf("session of the owner = %s", state)
	}
	owner, ownerKey := app.cookie, app.key

	app.cookie, app.key = nil, ""
	app.expect(200, app.send("POST", "/api/login", `{"password":"`+viewPassword+`"}`))
	if state := app.send("GET", "/api/session", "").Body.String(); !strings.Contains(state, `"signedIn":true,"viewOnly":true`) {
		t.Errorf("session of the view-only login = %s", state)
	}
	viewer, viewerKey := app.cookie, app.key

	own, visible := app.server.routes()
	for pattern := range own {
		method, path, _ := strings.Cut(pattern, " ")
		if response := app.send(method, wildcard.ReplaceAllString(path, "1"), "{}"); response.Code != 403 {
			t.Errorf("%s: %d for the view-only login", pattern, response.Code)
		}
	}
	for pattern := range visible {
		method, path, _ := strings.Cut(pattern, " ")
		if method != "GET" || strings.HasSuffix(path, "log") {
			t.Errorf("the view-only login can use %s", pattern)
		}
		if path == "/api/live" {
			continue
		}
		if response := app.send(method, wildcard.ReplaceAllString(path, "1"), ""); response.Code == 403 || response.Code == 401 {
			t.Errorf("%s: %d for the view-only login", pattern, response.Code)
		}
	}

	app.cookie, app.key = owner, ownerKey
	app.expect(204, app.send("DELETE", "/api/view-login", ""))
	app.expect(200, app.send("GET", "/api/history/size", ""))
	app.cookie, app.key = viewer, viewerKey
	app.expect(401, app.send("GET", "/api/history/size", ""))
}
