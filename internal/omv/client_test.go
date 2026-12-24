package omv

import (
	"bufio"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"slices"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func newSigner(t *testing.T) (string, ssh.Signer) {
	t.Helper()
	key, err := NewKey()
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.ParsePrivateKey([]byte(key))
	if err != nil {
		t.Fatal(err)
	}
	return key, signer
}

func authorized(signer ssh.Signer) string {
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey())))
}

func always(output string) func(string) string {
	return func(string) string { return output }
}

// startServer accepts one key of one account and answers every command.
func startServer(t *testing.T, host ssh.Signer, user string, allowed ssh.PublicKey, answer func(input string) string) string {
	t.Helper()
	config := &ssh.ServerConfig{
		PublicKeyCallback: func(meta ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if meta.User() != user || string(key.Marshal()) != string(allowed.Marshal()) {
				return nil, errors.New("unknown key")
			}
			return nil, nil
		},
	}
	config.AddHostKey(host)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			wire, err := listener.Accept()
			if err != nil {
				return
			}
			go serve(wire, config, answer)
		}
	}()
	return listener.Addr().String()
}

func serve(wire net.Conn, config *ssh.ServerConfig, answer func(input string) string) {
	defer wire.Close()
	_, channels, requests, err := ssh.NewServerConn(wire, config)
	if err != nil {
		return
	}
	go ssh.DiscardRequests(requests)
	for request := range channels {
		channel, requests, err := request.Accept()
		if err != nil {
			return
		}
		go func() {
			for request := range requests {
				request.Reply(request.Type == "exec", nil)
				if request.Type == "exec" {
					input, _ := bufio.NewReader(channel).ReadString('\n')
					io.WriteString(channel, answer(input))
					channel.Close()
				}
			}
		}()
	}
}

func TestWatch(t *testing.T) {
	key, own := newSigner(t)
	_, host := newSigner(t)
	address := startServer(t, host, reportUser, own.PublicKey(), always(`{"name":"nas","cpu":0.5}`+"\n"+
		`{"name":"nas","log":[{"level":99999999999999999999,"text":"odd"}],"disks":[{"name":"sda","size":1e300}]}`+"\n"))
	// The first address is not in use, like one of a Docker network.
	client, err := New(Connection{Addresses: []string{"127.0.0.1:1", address}, HostKey: authorized(host)}, key)
	if err != nil {
		t.Fatal(err)
	}
	var reports []Report
	err = client.Watch(t.Context(), func(from string, report Report) {
		if from != "127.0.0.1" {
			t.Errorf("address = %q", from)
		}
		reports = append(reports, report)
	})
	if !errors.Is(err, ErrReport) {
		t.Errorf("error = %v, want ErrReport when the script stops", err)
	}
	if len(reports) != 2 || reports[0].Name != "nas" || *reports[0].CPU != 0.5 || reports[1].CPU != nil ||
		reports[1].Log[0].Text != "odd" || reports[1].Disks[0].Size > 1e18 {
		t.Errorf("reports = %+v", reports)
	}
}

func TestWatchRefuses(t *testing.T) {
	key, own := newSigner(t)
	other, otherSigner := newSigner(t)
	_, host := newSigner(t)
	address := startServer(t, host, reportUser, own.PublicKey(), always(""))
	tests := map[string]struct {
		connection Connection
		key        string
		want       error
	}{
		"another server": {Connection{[]string{address}, authorized(otherSigner)}, key, ErrHostKey},
		"another key":    {Connection{[]string{address}, authorized(host)}, other, ErrUnauthorized},
		"no server":      {Connection{[]string{"127.0.0.1:1"}, authorized(host)}, key, ErrUnreachable},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			client, err := New(test.connection, test.key)
			if err != nil {
				t.Fatal(err)
			}
			if err := client.Watch(context.Background(), nil); !errors.Is(err, test.want) {
				t.Errorf("error = %v, want %v", err, test.want)
			}
		})
	}
}

func TestParseCode(t *testing.T) {
	_, host := newSigner(t)
	encode := func(text string) string { return base64.StdEncoding.EncodeToString([]byte(text)) }
	connection, err := ParseCode(encode("192.0.2.20 172.17.0.1 2001:db8::20 fe80::1 |2222|" + authorized(host) + "\n"))
	want := []string{"192.0.2.20:2222", "172.17.0.1:2222", "[2001:db8::20]:2222"}
	if err != nil || !slices.Equal(connection.Addresses, want) || connection.HostKey != authorized(host) {
		t.Errorf("ParseCode = %+v, %v", connection, err)
	}
	for _, code := range []string{"", "hello", encode("192.0.2.20|22"), encode("|22|" + authorized(host)), encode("192.0.2.20|0|" + authorized(host)), encode("192.0.2.20|22|ssh-rsa AAAA")} {
		if _, err := ParseCode(code); !errors.Is(err, ErrCode) {
			t.Errorf("ParseCode(%q) error = %v", code, err)
		}
	}
}

func TestSetupCommands(t *testing.T) {
	key, signer := newSigner(t)
	commands, err := SetupCommands(key)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(commands, authorized(signer)) || strings.Contains(commands, "PRIVATE KEY") {
		t.Error("the commands need the public key and must not contain the private one")
	}
	if strings.Contains(commands, "{{") || strings.Contains(commands, "\t") {
		t.Error("placeholders or tabs are left, and a shell completes file names on tabs")
	}
}

func TestProgramVersion(t *testing.T) {
	if !strings.Contains(reportScript, fmt.Sprintf("\nPROGRAM = %d\n", Program)) {
		t.Error("the program and the app do not agree on its version")
	}
}
