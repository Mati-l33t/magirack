package server

import (
	"strings"
	"testing"
)

func TestUPSConnection(t *testing.T) {
	app := newApp(t)
	app.setUp()
	if body := app.send("GET", "/api/ups", "").Body.String(); !strings.Contains(body, `"connected":false`) {
		t.Errorf("before the connection: %s", body)
	}
	app.expect(400, app.send("PUT", "/api/ups", `{"address":"http://192.0.2.10"}`))
	app.expect(502, app.send("PUT", "/api/ups", `{"address":"127.0.0.1:1"}`))
	app.expect(502, app.send("PUT", "/api/ups", `{"address":"127.0.0.1","name":"a b"}`))
	if body := app.send("GET", "/api/ups/cuts", "").Body.String(); strings.TrimSpace(body) != "[]" {
		t.Errorf("power cuts: %s", body)
	}
	app.expect(204, app.send("DELETE", "/api/ups", ""))
}
