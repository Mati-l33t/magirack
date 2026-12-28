package server

import (
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/Mati-l33t/magirack/internal/store"
)

func TestSigns(t *testing.T) {
	app := newApp(t)
	app.expect(http.StatusUnauthorized, app.send("PUT", "/api/signs", `{"nas":{"0":"Vault"}}`))
	app.setUp()
	for _, name := range []string{"pve", "tower"} {
		_, code := fakeProxmox(t, name)
		app.expect(http.StatusNoContent, app.send("POST", "/api/proxmox", `{"code":"`+code+`"}`))
	}
	app.expect(http.StatusNoContent, app.send("PUT", "/api/signs", `{"servers":{"1.pve":"  Atlas ","2.tower":"Tower"},"firewall":"Åland 📦"}`))
	// A server that is not mentioned keeps its name, and an empty name removes it.
	app.expect(http.StatusNoContent, app.send("PUT", "/api/signs", `{"servers":{"2.tower":""},"firewall":"Åland 📦"}`))
	want := store.Signs{Servers: map[string]string{"1.pve": "Atlas"}, NAS: map[int]string{}, Firewall: "Åland 📦"}
	if signs, err := app.store.Signs(); err != nil || !reflect.DeepEqual(signs, want) {
		t.Errorf("signs = %+v (%v), want %+v", signs, err, want)
	}

	app.expect(http.StatusNotFound, app.send("PUT", "/api/signs", `{"servers":{"3.pve":"Atlas"}}`))
	for _, name := range []string{strings.Repeat("a", 25), `two\nlines`} {
		app.expect(http.StatusBadRequest, app.send("PUT", "/api/signs", `{"switch":"`+name+`"}`))
		app.expect(http.StatusBadRequest, app.send("PUT", "/api/signs", `{"servers":{"1.pve":"`+name+`"}}`))
	}
	if signs, _ := app.store.Signs(); !reflect.DeepEqual(signs, want) {
		t.Errorf("a refused name was saved: %+v", signs)
	}
}
