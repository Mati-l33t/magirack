// Package control starts and stops guests, containers and virtual machines, and
// opens the consoles of guests.
//
// It is off until the owner turns it on for a server, uses keys of its own and
// refuses everything while two-factor login is off.
package control

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/Mati-l33t/magirack/internal/auth"
	"github.com/Mati-l33t/magirack/internal/monitor"
	"github.com/Mati-l33t/magirack/internal/omv"
	"github.com/Mati-l33t/magirack/internal/proxmox"
	"github.com/Mati-l33t/magirack/internal/store"
)

// GuestAccess is something that Proxmox allows with a token of its own.
type GuestAccess int

const (
	GuestPower GuestAccess = iota
	GuestConsoles
)

const (
	nasSetting = "openmediavault-control"
	// nasKeySetting holds the private SSH key for control.
	nasKeySetting = "openmediavault-control-key"

	// orderTimeout is long because Docker waits until a container has stopped.
	orderTimeout = 90 * time.Second
	openTimeout  = 15 * time.Second
)

var (
	ErrTwoFactor = errors.New("turn on two-factor login first")
	ErrOff       = errors.New("start and stop is turned off for this server")
	ErrNoConsole = errors.New("consoles are turned off")
	ErrNoServer  = errors.New("connect the server first")
)

// Control remembers which servers may be controlled.
type Control struct {
	auth    *auth.Auth
	store   *store.Store
	monitor *monitor.Service
	log     *slog.Logger

	mu sync.Mutex
	// guests holds the tokens by the number of the Proxmox connection.
	guests map[int]tokens
	nas    *omv.Controller
	// closeConsoles ends every console that was opened since the last Load.
	closeConsoles context.CancelFunc
	open          context.Context
}

// tokens are nil for what the owner does not allow.
type tokens struct {
	power, consoles *proxmox.Token
}

func New(auth *auth.Auth, store *store.Store, monitor *monitor.Service, log *slog.Logger) *Control {
	open, closeConsoles := context.WithCancel(context.Background())
	return &Control{auth: auth, store: store, monitor: monitor, log: log, open: open, closeConsoles: closeConsoles}
}

// Load applies the saved settings and closes all consoles. Call it whenever a
// connection or two-factor login changes. The connection is nil without a NAS.
func (c *Control) Load(nas *omv.Connection) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.guests, c.nas = map[int]tokens{}, nil
	c.closeConsoles()
	c.open, c.closeConsoles = context.WithCancel(context.Background())

	servers, err := c.store.ProxmoxServers()
	if err != nil {
		return err
	}
	for _, server := range servers {
		if server.Connection != nil {
			c.guests[server.ID] = tokens{server.Power, server.Consoles}
		}
	}
	var enabled bool
	if _, err := c.store.Setting(nasSetting, &enabled); err != nil {
		return err
	}
	if enabled && nas != nil {
		key, err := c.nasKey()
		if err != nil {
			return err
		}
		if c.nas, err = omv.NewController(*nas, key); err != nil {
			return err
		}
	}
	state, err := c.auth.TwoFactor()
	if err != nil {
		return err
	}
	allowed := monitor.Control{NAS: state.Enabled && c.nas != nil, Servers: map[int]monitor.HostControl{}}
	for id, tokens := range c.guests {
		allowed.Servers[id] = monitor.HostControl{
			Guests:   state.Enabled && tokens.power != nil,
			Consoles: state.Enabled && tokens.consoles != nil,
		}
	}
	c.monitor.SetControl(allowed)
	return nil
}

// Info describes the state of one server for the settings page.
type Info struct {
	Enabled bool `json:"enabled"`
	// TwoFactor has to be on before anything can be controlled.
	TwoFactor bool `json:"twoFactor"`
	// Commands prepare the server, or are empty when the browser knows them.
	Commands string `json:"commands"`
}

func (c *Control) Guests(server int, access GuestAccess) (Info, error) {
	state, err := c.auth.TwoFactor()
	return Info{Enabled: c.token(server, access) != nil, TwoFactor: state.Enabled}, err
}

// token returns nil when the owner does not allow the access.
func (c *Control) token(server int, access GuestAccess) *proxmox.Token {
	c.mu.Lock()
	defer c.mu.Unlock()
	if access == GuestConsoles {
		return c.guests[server].consoles
	}
	return c.guests[server].power
}

func (c *Control) NAS() (Info, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	state, err := c.auth.TwoFactor()
	if err != nil {
		return Info{}, err
	}
	key, err := c.nasKey()
	if err != nil {
		return Info{}, err
	}
	commands, err := omv.ControlCommands(key)
	return Info{Enabled: c.nas != nil, TwoFactor: state.Enabled, Commands: commands}, err
}

// nasKey creates the key when it is needed for the first time.
func (c *Control) nasKey() (string, error) {
	var key string
	if found, err := c.store.Setting(nasKeySetting, &key); found || err != nil {
		return key, err
	}
	key, err := omv.NewKey()
	if err != nil {
		return "", err
	}
	return key, c.store.SaveSetting(nasKeySetting, key)
}

// EnableGuests tests the token before saving it. Load has to follow.
func (c *Control) EnableGuests(ctx context.Context, server int, access GuestAccess, token proxmox.Token) error {
	if err := c.needTwoFactor(); err != nil {
		return err
	}
	watched := c.monitor.Server(server)
	if watched == nil {
		return ErrNoServer
	}
	if err := testToken(ctx, watched.Path(), access, token); err != nil {
		return err
	}
	return c.saveToken(server, access, &token)
}

func (c *Control) saveToken(server int, access GuestAccess, token *proxmox.Token) error {
	if access == GuestConsoles {
		return c.store.SaveProxmoxConsoles(server, token)
	}
	return c.store.SaveProxmoxPower(server, token)
}

func testToken(ctx context.Context, connection proxmox.Connection, access GuestAccess, token proxmox.Token) error {
	if access == GuestConsoles {
		consoles, err := proxmox.NewConsoles(connection, token)
		if err != nil {
			return err
		}
		return consoles.Test(ctx)
	}
	controller, err := proxmox.NewController(connection, token)
	if err != nil {
		return err
	}
	return controller.Test(ctx)
}

// EnableNAS tests the connection before saving the choice. Load has to follow.
func (c *Control) EnableNAS(ctx context.Context, nas *omv.Connection) error {
	if err := c.needTwoFactor(); err != nil {
		return err
	}
	if nas == nil {
		return ErrNoServer
	}
	c.mu.Lock()
	key, err := c.nasKey()
	c.mu.Unlock()
	if err != nil {
		return err
	}
	controller, err := omv.NewController(*nas, key)
	if err != nil {
		return err
	}
	if err := controller.Test(ctx); err != nil {
		return err
	}
	return c.store.SaveSetting(nasSetting, true)
}

// DisableGuests forgets a token. Load has to follow.
func (c *Control) DisableGuests(server int, access GuestAccess) error {
	return c.saveToken(server, access, nil)
}

// DisableNAS also forgets the key, so the old one can never be used again.
// Load has to follow.
func (c *Control) DisableNAS() error {
	return errors.Join(c.store.DeleteSetting(nasSetting), c.store.DeleteSetting(nasKeySetting))
}

func (c *Control) needTwoFactor() error {
	state, err := c.auth.TwoFactor()
	if err == nil && !state.Enabled {
		return ErrTwoFactor
	}
	return err
}

// PowerGuest starts a task in Proxmox and returns its ID.
func (c *Control) PowerGuest(ctx context.Context, guest store.GuestKey, action, address string) (task string, err error) {
	if err := c.needTwoFactor(); err != nil {
		return "", err
	}
	token := c.token(guest.Server, GuestPower)
	if token == nil {
		return "", ErrOff
	}
	watched, err := c.monitor.Guest(guest)
	if err != nil {
		return "", err
	}
	node, kind, err := watched.LocateGuest(guest.Guest)
	if err != nil {
		return "", err
	}
	controller, err := proxmox.NewController(watched.Path(), *token)
	if err != nil {
		return "", err
	}
	task, err = controller.Power(ctx, node, kind, guest.Guest, action)
	c.log.Info("guest control", "action", action, "server", node, "guest", guest.Guest, "address", address, "error", err)
	return task, err
}

// PowerNAS returns when the server has done what was asked, or has accepted it.
func (c *Control) PowerNAS(ctx context.Context, order omv.Order, address string) error {
	if err := c.needTwoFactor(); err != nil {
		return err
	}
	c.mu.Lock()
	controller := c.nas
	c.mu.Unlock()
	if controller == nil {
		return ErrOff
	}
	ctx, cancel := context.WithTimeout(ctx, orderTimeout)
	defer cancel()
	err := controller.Do(ctx, order)
	c.log.Info("NAS control", "action", order.Action, "kind", order.Kind, "name", order.Name, "address", address, "error", err)
	return err
}

// UseConsole opens the console of a guest and passes it on. The context given to
// use ends when the owner turns consoles off. An error means that nothing was opened.
func (c *Control) UseConsole(ctx context.Context, guest store.GuestKey, address string, use func(context.Context, *proxmox.Console)) error {
	log := c.log.With("connection", guest.Server, "guest", guest.Guest, "address", address)
	console, open, err := c.openConsole(ctx, guest)
	if err != nil {
		log.Warn("console not opened", "error", err)
		return err
	}
	log.Info("console opened")
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(open, cancel)()

	started := time.Now()
	use(ctx, console)
	console.Close()
	log.Info("console closed", "after", time.Since(started).Round(time.Second))
	return nil
}

func (c *Control) openConsole(ctx context.Context, guest store.GuestKey) (*proxmox.Console, context.Context, error) {
	if err := c.needTwoFactor(); err != nil {
		return nil, nil, err
	}
	c.mu.Lock()
	token, open := c.guests[guest.Server].consoles, c.open
	c.mu.Unlock()
	if token == nil {
		return nil, nil, ErrNoConsole
	}
	watched, err := c.monitor.Guest(guest)
	if err != nil {
		return nil, nil, err
	}
	node, kind, err := watched.LocateGuest(guest.Guest)
	if err != nil {
		return nil, nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, openTimeout)
	defer cancel()
	screen, err := watched.HasScreen(ctx, node, kind, guest.Guest)
	if err != nil {
		return nil, nil, err
	}
	// Both requests for a console have to reach the same server of a cluster.
	consoles, err := proxmox.NewConsoles(watched.Path(), *token)
	if err != nil {
		return nil, nil, err
	}
	var console *proxmox.Console
	if screen {
		console, err = consoles.OpenScreen(ctx, node, guest.Guest)
	} else {
		console, err = consoles.OpenTerminal(ctx, node, kind, guest.Guest)
	}
	return console, open, err
}
