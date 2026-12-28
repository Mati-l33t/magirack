package server

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Mati-l33t/magirack/internal/store"
)

func TestBrand(t *testing.T) {
	app := newApp(t)
	app.setUp()
	const picture = `<svg xmlns="http://www.w3.org/2000/svg"/>`
	response := app.send("POST", "/api/icons", picture)
	app.expect(200, response)
	var icon struct{ ID string }
	if err := json.Unmarshal(response.Body.Bytes(), &icon); err != nil {
		t.Fatal(err)
	}

	app.expect(400, app.send("PUT", "/api/brand", `{"name":"`+strings.Repeat("a", 25)+`"}`))
	app.expect(404, app.send("PUT", "/api/brand", `{"logo":"upload-unknown"}`))
	app.expect(204, app.send("PUT", "/api/brand", `{"name":" The Basement ","logo":"`+icon.ID+`"}`))
	want := `"brand":{"name":"The Basement","logo":"` + icon.ID + `"}`
	if state := app.send("GET", "/api/session", "").Body.String(); !strings.Contains(state, want) {
		t.Errorf("session = %s, want %s", state, want)
	}

	// The logo is in use, so cleaning up leaves it alone.
	app.expect(200, app.send("POST", "/api/icons", strings.Replace(picture, "/>", "> </svg>", 1)))
	if err := app.store.DeleteUnusedIcons(-time.Hour); err != nil {
		t.Fatal(err)
	}
	app.expect(200, app.send("GET", "/api/icons/"+icon.ID, ""))

	// Before signing in nobody learns the name.
	app.cookie = nil
	if state := app.send("GET", "/api/session", "").Body.String(); strings.Contains(state, "Basement") {
		t.Errorf("session without a login = %s", state)
	}
	if brand, err := app.store.Brand(); err != nil || brand != (store.Brand{Name: "The Basement", Logo: icon.ID}) {
		t.Errorf("brand = %+v, %v", brand, err)
	}
}
