package linuxnas

import (
	"errors"
	"strings"
	"testing"

	"github.com/Mati-l33t/magirack/internal/nas"
)

func TestController(t *testing.T) {
	key, own := newSigner(t)
	_, host := newSigner(t)
	var orders []string
	address := startServer(t, host, controlUser, own.PublicKey(), func(input string) string {
		orders = append(orders, strings.TrimSpace(input))
		if strings.Contains(input, "locked") {
			return `{"error":"It is locked"}` + "\n"
		}
		return `{"done":true}` + "\n"
	})
	controller, err := NewController(Connection{Addresses: []string{address}, HostKey: authorized(host)}, key)
	if err != nil {
		t.Fatal(err)
	}
	if err := controller.Test(t.Context()); err != nil {
		t.Errorf("test: %v", err)
	}
	if err := controller.Do(t.Context(), nas.Order{Kind: nas.KindContainer, Name: "web", Action: "reboot"}); err != nil {
		t.Errorf("restart: %v", err)
	}
	var refused nas.RefusedError
	if err := controller.Do(t.Context(), nas.Order{Kind: nas.KindVM, Name: "locked", Action: "start"}); !errors.As(err, &refused) || refused.Reason != "It is locked" {
		t.Errorf("refused: %v", err)
	}
	for _, order := range []nas.Order{{Kind: "service", Name: "ssh", Action: "stop"}, {Kind: nas.KindVM, Name: "", Action: "stop"}, {Kind: nas.KindVM, Name: "a", Action: "undefine"}, {Kind: kindCheck}} {
		if err := controller.Do(t.Context(), order); !errors.As(err, &refused) {
			t.Errorf("%+v: %v", order, err)
		}
	}
	want := `{"kind":"container","name":"web","action":"reboot"}`
	if len(orders) != 3 || orders[1] != want {
		t.Errorf("orders = %q", orders)
	}
}

// The account for reading must never be able to control anything.
func TestSetupsAreSeparate(t *testing.T) {
	key, _ := newSigner(t)
	reading, err := SetupCommands(key)
	if err != nil {
		t.Fatal(err)
	}
	control, err := ControlCommands(key)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(reading, "magirack-control") || strings.Contains(control, "magirack-report") {
		t.Error("the setups share something")
	}
	for name, commands := range map[string]string{"reading": reading, "control": control} {
		if strings.Contains(commands, "{{") || strings.Contains(commands, "PRIVATE KEY") {
			t.Errorf("%s: unfinished or secret text in the commands", name)
		}
		// History expansion of an interactive shell would change these lines.
		for line := range strings.Lines(commands) {
			if strings.Contains(strings.ReplaceAll(line, "!=", ""), "!") && !strings.HasPrefix(line, "#!") {
				t.Errorf("%s: exclamation mark in %q", name, line)
			}
		}
	}
}
