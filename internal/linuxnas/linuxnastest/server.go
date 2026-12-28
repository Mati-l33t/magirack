// Package linuxnastest stands in for a server that was prepared with the setup commands.
package linuxnastest

import (
	"bufio"
	"errors"
	"io"
	"net"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

// Server is an SSH server that answers every command.
type Server struct {
	Host ssh.Signer
	// Accepts tells whether an account may sign in with a key.
	Accepts func(user, key string) bool
	// Answer gets the first line that was sent to the command.
	Answer func(user, input string) string
	// Stays tells whether a command goes on until its input ends. It can be nil.
	Stays func(input string) bool
}

// Authorized writes the public half of a key as in the file "authorized_keys".
func Authorized(key ssh.PublicKey) string {
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key)))
}

// Start returns the address of the server, which stops at the end of the test.
func (s Server) Start(t testing.TB, listen string) string {
	t.Helper()
	config := &ssh.ServerConfig{
		PublicKeyCallback: func(meta ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if !s.Accepts(meta.User(), Authorized(key)) {
				return nil, errors.New("unknown key")
			}
			return nil, nil
		},
	}
	config.AddHostKey(s.Host)
	listener, err := net.Listen("tcp", net.JoinHostPort(listen, "0"))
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
			go s.serve(wire, config)
		}
	}()
	return listener.Addr().String()
}

func (s Server) serve(wire net.Conn, config *ssh.ServerConfig) {
	defer wire.Close()
	connection, channels, requests, err := ssh.NewServerConn(wire, config)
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
					reader := bufio.NewReader(channel)
					input, _ := reader.ReadString('\n')
					io.WriteString(channel, s.Answer(connection.User(), input))
					if s.Stays != nil && s.Stays(input) {
						io.Copy(io.Discard, reader)
					}
					channel.Close()
				}
			}
		}()
	}
}
