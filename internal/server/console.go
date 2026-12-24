package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/coder/websocket"

	"github.com/Mati-l33t/magirack/internal/control"
	"github.com/Mati-l33t/magirack/internal/monitor"
	"github.com/Mati-l33t/magirack/internal/proxmox"
)

const (
	// maxConsoleInput limits what can be pasted at once. Proxmox accepts 128 KiB.
	maxConsoleInput = 64 << 10
	maxTerminalSize = 1000
)

// consoleGreeting is the first message to the browser.
type consoleGreeting struct {
	Terminal bool `json:"terminal"`
	// Password belongs to the VNC protocol and is valid for this screen only.
	Password string `json:"password,omitempty"`
	Error    string `json:"error,omitempty"`
}

type terminalSize struct {
	Columns uint16 `json:"columns"`
	Rows    uint16 `json:"rows"`
}

// console connects a browser with the console of a guest. After the greeting,
// binary messages carry the VNC protocol of a screen, or the input and output of
// a terminal. A text message from the browser is the size of its terminal.
func (s *Server) console(w http.ResponseWriter, r *http.Request) {
	guest, err := monitor.ParseGuest(r.PathValue("guest"))
	if err != nil {
		s.reply(w, http.StatusNotFound, failure{err.Error()})
		return
	}
	browser, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{socketProtocol}})
	if err != nil {
		s.Log.Debug("opening a console connection", "error", err)
		return
	}
	defer browser.CloseNow()
	browser.SetReadLimit(maxConsoleInput)

	err = s.Control.UseConsole(r.Context(), guest, s.clientAddress(r), func(ctx context.Context, console *proxmox.Console) {
		greeting := consoleGreeting{Terminal: console.Terminal, Password: console.Password}
		if greet(ctx, browser, greeting) == nil {
			s.relay(ctx, r, browser, console)
		}
	})
	if err != nil {
		greet(r.Context(), browser, consoleGreeting{Error: explainConsole(err)})
	}
	browser.Close(websocket.StatusNormalClosure, "")
}

func greet(ctx context.Context, browser *websocket.Conn, greeting consoleGreeting) error {
	message, err := json.Marshal(greeting)
	if err != nil {
		return err
	}
	return send(ctx, browser, websocket.MessageText, message)
}

func send(ctx context.Context, browser *websocket.Conn, kind websocket.MessageType, message []byte) error {
	return within(ctx, func(ctx context.Context) error { return browser.Write(ctx, kind, message) })
}

// relay copies in both directions until one side leaves or the session ends.
func (s *Server) relay(ctx context.Context, r *http.Request, browser *websocket.Conn, console *proxmox.Console) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		defer cancel()
		for {
			output, err := console.Read(ctx)
			if err != nil {
				// The guest ended it, which is no failure for the browser.
				browser.Close(websocket.StatusNormalClosure, "")
				return
			}
			if send(ctx, browser, websocket.MessageBinary, output) != nil {
				return
			}
		}
	}()
	go func() {
		defer cancel()
		for {
			kind, input, err := browser.Read(ctx)
			if err != nil || pass(ctx, console, kind, input) != nil {
				return
			}
		}
	}()

	recheck := time.NewTicker(recheckEvery)
	defer recheck.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-recheck.C:
			if !s.validSession(r) {
				browser.Close(statusSignedOut, "signed out")
				return
			}
			if within(ctx, browser.Ping) != nil || within(ctx, console.Ping) != nil {
				return
			}
		}
	}
}

// pass sends one message of the browser to the console.
func pass(ctx context.Context, console *proxmox.Console, kind websocket.MessageType, input []byte) error {
	return within(ctx, func(ctx context.Context) error {
		if kind == websocket.MessageBinary {
			return console.Write(ctx, input)
		}
		var size terminalSize
		if err := json.Unmarshal(input, &size); err != nil {
			return err
		}
		if size.Columns == 0 || size.Rows == 0 {
			return nil
		}
		return console.Resize(ctx, min(size.Columns, maxTerminalSize), min(size.Rows, maxTerminalSize))
	})
}

func explainConsole(err error) string {
	var refused proxmox.StatusError
	switch {
	case errors.Is(err, control.ErrTwoFactor):
		return "Turn on two-factor login first."
	case errors.Is(err, control.ErrNoConsole):
		return "Consoles are turned off."
	case errors.Is(err, monitor.ErrUnknownGuest):
		return "This guest does not exist any more."
	case errors.Is(err, proxmox.ErrTicket):
		return "Proxmox refused to open the console. It needs Proxmox VE 9.1 or newer."
	case errors.Is(err, proxmox.ErrUnauthorized), errors.Is(err, proxmox.ErrForbidden):
		return "Proxmox does not accept the token for consoles any more. Turn consoles off and on again in the settings."
	case errors.As(err, &refused):
		return "Proxmox could not open the console: " + refused.Reason()
	default:
		return "Proxmox did not open the console."
	}
}
