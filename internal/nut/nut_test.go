package nut

import (
	"bufio"
	"context"
	"errors"
	"net"
	"slices"
	"strings"
	"testing"
	"time"
)

// serve answers like the server of NUT does.
func serve(t *testing.T, answers map[string]string) Connection {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				for lines := bufio.NewScanner(conn); lines.Scan(); {
					answer, known := answers[lines.Text()]
					if !known {
						answer = "ERR UNKNOWN-UPS"
					}
					conn.Write([]byte(answer + "\n"))
				}
			}()
		}
	}()
	return Connection{Host: "127.0.0.1", Port: listener.Addr().(*net.TCPAddr).Port}
}

func TestRead(t *testing.T) {
	connection := serve(t, map[string]string{
		"LIST UPS":           "BEGIN LIST UPS\nUPS office \"In the \\\"office\\\"\"\nEND LIST UPS",
		"LIST VAR office":    "BEGIN LIST VAR office\nVAR office battery.charge \"97\"\nVAR office ups.model \"Smart 1500\"\nVAR office ups.id \"\"\nEND LIST VAR office",
		"LIST VAR unplugged": "ERR DRIVER-NOT-CONNECTED",
	})
	found, err := Test(context.Background(), connection)
	if err != nil || found.Name != "office" {
		t.Fatalf("got %+v, %v", found, err)
	}
	session, err := Open(context.Background(), found)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	for range 2 {
		ups, err := session.Read("office")
		if err != nil || ups.Values["battery.charge"] != "97" || ups.Values["ups.model"] != "Smart 1500" || len(ups.Values) != 3 {
			t.Fatalf("got %+v, %v", ups, err)
		}
	}
	if _, err := session.Read("unplugged"); !errors.Is(err, ErrDriver) {
		t.Errorf("without contact: %v", err)
	}
	if _, err := session.Read("missing"); !errors.Is(err, ErrNone) {
		t.Errorf("unknown: %v", err)
	}
}

func TestChoice(t *testing.T) {
	several := serve(t, map[string]string{"LIST UPS": "BEGIN LIST UPS\nUPS a \"\"\nUPS b \"\"\nEND LIST UPS"})
	var choice *SeveralError
	if _, err := Test(context.Background(), several); !errors.As(err, &choice) || !slices.Equal(choice.Names, []string{"a", "b"}) {
		t.Errorf("several: %v", err)
	}
	none := serve(t, map[string]string{"LIST UPS": "BEGIN LIST UPS\nEND LIST UPS"})
	if _, err := Test(context.Background(), none); !errors.Is(err, ErrNone) {
		t.Errorf("none: %v", err)
	}
	other := serve(t, map[string]string{"LIST UPS": "HTTP/1.1 400 Bad Request"})
	if _, err := Test(context.Background(), other); err == nil || !strings.Contains(err.Error(), "not NUT") {
		t.Errorf("another server: %v", err)
	}
}

func TestParse(t *testing.T) {
	for address, want := range map[string]string{
		" 192.0.2.4 ": "192.0.2.4", "192.0.2.4:3493": "192.0.2.4", "nas.example:3500": "nas.example:3500", "2001:db8::4": "2001:db8::4", "[2001:db8::4]:99": "[2001:db8::4]:99",
	} {
		connection, err := Parse(address, "")
		if err != nil || connection.Address() != want {
			t.Errorf("%q: got %q, %v", address, connection.Address(), err)
		}
	}
	for _, address := range []string{"", "http://nas", "nas:0", "nas:x", "a b", "-nas"} {
		if _, err := Parse(address, ""); !errors.Is(err, ErrAddress) {
			t.Errorf("%q was accepted", address)
		}
	}
	if _, err := Parse("nas", "a\nb"); err == nil {
		t.Error("a name with a line break was accepted")
	}
}

func TestSilentServer(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	started := time.Now()
	port := listener.Addr().(*net.TCPAddr).Port
	if _, err := Test(ctx, Connection{Host: "127.0.0.1", Port: port}); err == nil || time.Since(started) > patience/2 {
		t.Errorf("waited %s for a server that does not answer: %v", time.Since(started), err)
	}
}
