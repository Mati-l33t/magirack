package linuxnas

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/Mati-l33t/magirack/internal/bounds"
	"github.com/Mati-l33t/magirack/internal/nas"
)

// Program is the version of the program that this app installs on the server.
const Program = 6

// logProgram is the first program that sends the logs of containers.
const logProgram = 6

const (
	dialTimeout = 10 * time.Second
	// silence is how long a report may take. The first one waits for disks.
	silence   = 30 * time.Second
	maxReport = 8 << 20
)

// Client starts the report script and reads what it prints.
type Client struct {
	connection Connection
	config     *ssh.ClientConfig

	mu sync.Mutex
	// logs is nil while there is no connection.
	logs *containerLogs
}

func New(connection Connection, key string) (*Client, error) {
	return newClient(connection, key, reportUser)
}

func newClient(connection Connection, key, user string) (*Client, error) {
	signer, err := ssh.ParsePrivateKey([]byte(key))
	if err != nil {
		return nil, fmt.Errorf("reading the SSH key: %w", err)
	}
	hostKey, _, _, _, err := ssh.ParseAuthorizedKey([]byte(connection.HostKey))
	if err != nil {
		return nil, fmt.Errorf("reading the host key: %w", err)
	}
	return &Client{
		connection: connection,
		config: &ssh.ClientConfig{
			User:              user,
			Auth:              []ssh.AuthMethod{ssh.PublicKeys(signer)},
			HostKeyAlgorithms: []string{ssh.KeyAlgoED25519},
			HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
				if string(key.Marshal()) != string(hostKey.Marshal()) {
					return nas.ErrIdentity
				}
				return nil
			},
		},
	}, nil
}

// System is empty, because the program works on several.
func (c *Client) System() string {
	return ""
}

// Watch passes on reports until the context ends or the connection breaks.
// The address is the one that answered.
func (c *Client) Watch(ctx context.Context, received func(address string, report nas.Report)) error {
	wire, client, err := c.dial(ctx)
	if err != nil {
		return err
	}
	defer client.Close()
	defer context.AfterFunc(ctx, func() { client.Close() })()
	logs := newContainerLogs(client)
	c.setLogs(logs)
	defer func() {
		c.setLogs(nil)
		logs.close()
	}()

	session, err := client.NewSession()
	if err != nil {
		return fmt.Errorf("%w: %w", nas.ErrReport, err)
	}
	output, err := session.StdoutPipe()
	if err != nil {
		return err
	}
	// The server ignores this name, because the key belongs to one command. It
	// sends reports when it gets no input.
	if err := session.Start("report"); err != nil {
		return fmt.Errorf("%w: %w", nas.ErrReport, err)
	}
	address, _, err := net.SplitHostPort(wire.RemoteAddr().String())
	if err != nil {
		return err
	}
	lines := bufio.NewScanner(output)
	lines.Buffer(nil, maxReport)
	for {
		if err := wire.SetReadDeadline(time.Now().Add(silence)); err != nil {
			return err
		}
		if !lines.Scan() {
			break
		}
		var report nas.Report
		if err := json.Unmarshal(lines.Bytes(), &report); err != nil && !oddValue(err) {
			return fmt.Errorf("%w: %w", nas.ErrReport, err)
		}
		bounds.Clamp(&report)
		report.Outdated, report.AppLogs = report.Program < Program, report.Program >= logProgram
		if report.System == "" {
			// The first programs only knew this system.
			report.System = nas.OpenMediaVault
		}
		logs.know(report)
		received(address, report)
	}
	return firstError(ctx.Err(), fmt.Errorf("%w: %w", nas.ErrReport, firstError(lines.Err(), errors.New("it stopped"))))
}

func (c *Client) setLogs(logs *containerLogs) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.logs = logs
}

// AppLog returns what a container wrote lately. It uses the connection of Watch.
func (c *Client) AppLog(ctx context.Context, name string) ([]nas.LogLine, error) {
	c.mu.Lock()
	logs := c.logs
	c.mu.Unlock()
	if logs == nil {
		return nil, nas.ErrUnreachable
	}
	return logs.read(ctx, name)
}

// oddValue tells whether only a part of the report could not be read. The rest
// of it is still there.
func oddValue(err error) bool {
	var odd *json.UnmarshalTypeError
	return errors.As(err, &odd) && odd.Field != ""
}

func firstError(first, second error) error {
	if first != nil {
		return first
	}
	return second
}

// dial tries every address and keeps the first one with the right host key.
func (c *Client) dial(ctx context.Context) (net.Conn, *ssh.Client, error) {
	ctx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()
	type attempt struct {
		wire   net.Conn
		client *ssh.Client
		err    error
	}
	attempts := make(chan attempt)
	for _, address := range c.connection.Addresses {
		go func() {
			wire, client, err := c.open(ctx, address)
			select {
			case attempts <- attempt{wire, client, err}:
			case <-ctx.Done():
				if client != nil {
					client.Close()
				}
			}
		}()
	}
	failure := nas.ErrUnreachable
	for range c.connection.Addresses {
		select {
		case result := <-attempts:
			if result.err == nil {
				return result.wire, result.client, nil
			}
			if !errors.Is(result.err, nas.ErrUnreachable) {
				failure = result.err
			}
		case <-ctx.Done():
			return nil, nil, failure
		}
	}
	return nil, nil, failure
}

func (c *Client) open(ctx context.Context, address string) (net.Conn, *ssh.Client, error) {
	wire, err := (&net.Dialer{}).DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %w", nas.ErrUnreachable, err)
	}
	if deadline, ok := ctx.Deadline(); ok {
		wire.SetDeadline(deadline)
	}
	connection, channels, requests, err := ssh.NewClientConn(wire, address, c.config)
	if err != nil {
		wire.Close()
		switch {
		case errors.Is(err, nas.ErrIdentity):
			return nil, nil, nas.ErrIdentity
		case strings.Contains(err.Error(), "unable to authenticate"):
			return nil, nil, fmt.Errorf("%w: %w", nas.ErrUnauthorized, err)
		default:
			return nil, nil, fmt.Errorf("%w: %w", nas.ErrUnreachable, err)
		}
	}
	wire.SetDeadline(time.Time{})
	return wire, ssh.NewClient(connection, channels, requests), nil
}
