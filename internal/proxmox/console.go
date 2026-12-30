package proxmox

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/coder/websocket"
)

const (
	consolePrivilege = "VM.Console"

	// maxFrameSize is the most that Proxmox sends or accepts at once.
	maxFrameSize = 128 << 10
)

var (
	// ErrNoConsole means that a token works, but may not open consoles.
	ErrNoConsole = errors.New("the API token may not open consoles")
	// ErrTicket means that Proxmox does not accept its own ticket. Before
	// version 9.1 it does not support them for tokens.
	ErrTicket = errors.New("the server refused the console ticket")
)

// Consoles opens the terminals and screens of guests. It uses a token of its
// own, like the Controller.
type Consoles struct {
	client *Client
	// upgrade opens connections that stay open, which the client does not allow.
	upgrade *http.Client
}

// NewConsoles reaches the same server as the connection for reading.
func NewConsoles(connection Connection, token Token) (*Consoles, error) {
	connection.TokenID, connection.Secret = token.ID, token.Secret
	client, err := New(connection)
	if err != nil {
		return nil, err
	}
	transport, err := newTransport(connection)
	if err != nil {
		return nil, err
	}
	transport.Protocols = new(http.Protocols)
	transport.Protocols.SetHTTP1(true)
	return &Consoles{client, &http.Client{
		Transport: transport,
		// Another address must not get the token.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

// Test checks the permissions of the token without opening anything.
func (c *Consoles) Test(ctx context.Context) error {
	allowed, err := c.client.allowed(ctx, consolePrivilege)
	if err == nil && !allowed {
		return ErrNoConsole
	}
	return err
}

// Console is an open terminal, or the screen of a virtual machine.
type Console struct {
	Terminal bool
	// Password is asked for by the VNC protocol of a screen. It is valid for
	// this connection only.
	Password string

	connection *websocket.Conn
}

// access is what Proxmox hands out for one connection.
type access struct {
	User     string `json:"user"`
	Ticket   string `json:"ticket"`
	Password string `json:"password"`
	Port     Number `json:"port"`
}

// OpenTerminal opens the text console of a container, or of a virtual machine
// that has a serial port instead of a screen.
func (c *Consoles) OpenTerminal(ctx context.Context, node, kind string, guest int) (*Console, error) {
	path := guestPath(node, kind, guest, "")
	var access access
	if err := c.client.request(ctx, http.MethodPost, path+"/termproxy", url.Values{}, &access); err != nil {
		return nil, err
	}
	connection, err := c.connect(ctx, path, access)
	if err != nil {
		return nil, err
	}
	if err := signIn(ctx, connection, access); err != nil {
		connection.CloseNow()
		return nil, err
	}
	return &Console{Terminal: true, connection: connection}, nil
}

// OpenScreen opens the screen of a virtual machine, which speaks VNC.
func (c *Consoles) OpenScreen(ctx context.Context, node string, guest int) (*Console, error) {
	path := guestPath(node, KindVM, guest, "")
	var access access
	options := url.Values{"websocket": {"1"}, "generate-password": {"1"}}
	if err := c.client.request(ctx, http.MethodPost, path+"/vncproxy", options, &access); err != nil {
		return nil, err
	}
	connection, err := c.connect(ctx, path, access)
	if err != nil {
		return nil, err
	}
	return &Console{Password: access.Password, connection: connection}, nil
}

func (c *Consoles) connect(ctx context.Context, path string, access access) (*websocket.Conn, error) {
	query := url.Values{
		"port":      {strconv.Itoa(int(access.Port.Value))},
		"vncticket": {access.Ticket},
	}
	connection, response, err := websocket.Dial(ctx, c.client.base+path+"/vncwebsocket?"+query.Encode(), &websocket.DialOptions{
		HTTPClient:   c.upgrade,
		HTTPHeader:   http.Header{"Authorization": {c.client.token}},
		Subprotocols: []string{"binary"},
	})
	if err != nil {
		if response != nil && (response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden) {
			return nil, ErrTicket
		}
		// The error of the library contains the address with the ticket.
		return nil, fmt.Errorf("%s: opening the connection failed", path)
	}
	connection.SetReadLimit(2 * maxFrameSize)
	return connection, nil
}

// signIn is the first exchange with a terminal. Proxmox closes the connection
// when it does not accept the ticket.
func signIn(ctx context.Context, connection *websocket.Conn, access access) error {
	line := access.User + ":" + access.Ticket + "\n"
	if err := connection.Write(ctx, websocket.MessageBinary, []byte(line)); err != nil {
		return err
	}
	_, answer, err := connection.Read(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return ErrTicket
	}
	if !bytes.Equal(answer, []byte("OK")) {
		return ErrTicket
	}
	return nil
}

// Read waits for output.
func (c *Console) Read(ctx context.Context) ([]byte, error) {
	_, data, err := c.connection.Read(ctx)
	return data, err
}

// Write sends input.
func (c *Console) Write(ctx context.Context, data []byte) error {
	if c.Terminal {
		data = append([]byte("0:"+strconv.Itoa(len(data))+":"), data...)
	}
	return c.connection.Write(ctx, websocket.MessageBinary, data)
}

// Resize tells a terminal how much fits on the screen of the user.
func (c *Console) Resize(ctx context.Context, columns, rows uint16) error {
	if !c.Terminal {
		return nil
	}
	return c.connection.Write(ctx, websocket.MessageBinary, fmt.Appendf(nil, "1:%d:%d:", columns, rows))
}

// Ping notices when the server is gone. It needs a Read at the same time.
func (c *Console) Ping(ctx context.Context) error {
	return c.connection.Ping(ctx)
}

// Close ends the connection. A terminal keeps running inside the guest.
func (c *Console) Close() {
	c.connection.Close(websocket.StatusNormalClosure, "")
}
