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
	"github.com/Mati-l33t/magirack/internal/linuxnas"
	"github.com/Mati-l33t/magirack/internal/monitor"
	"github.com/Mati-l33t/magirack/internal/nas"
	"github.com/Mati-l33t/magirack/internal/proxmox"
	"github.com/Mati-l33t/magirack/internal/store"
	"github.com/Mati-l33t/magirack/internal/truenas"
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
	// trueNASSetting holds the key for control over the API of TrueNAS.
	trueNASSetting = "truenas-control"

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
	nas    nas.Controller
	// dockers holds the Docker servers that may be controlled, by their number.
	dockers map[int]nas.Controller
	// hasProgram is false for TrueNAS, which needs no commands with a key of MagiRack.
	hasProgram bool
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

// NAS is the connection to the NAS. Only one of the two is there, or none.
type NAS struct {
	Program *linuxnas.Connection
	TrueNAS *truenas.Connection
}

// Load applies the saved settings and closes all consoles. Call it whenever a
// connection or two-factor login changes.
func (c *Control) Load(connected NAS) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.guests, c.nas, c.dockers = map[int]tokens{}, nil, nil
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
	if c.nas, err = c.nasController(connected); err != nil {
		return err
	}
	if c.dockers, err = c.dockerControllers(); err != nil {
		return err
	}
	c.hasProgram = connected.TrueNAS == nil
	state, err := c.auth.TwoFactor()
	if err != nil {
		return err
	}
	allowed := monitor.Control{NAS: state.Enabled && c.nas != nil, Dockers: map[int]bool{}, Servers: map[int]monitor.HostControl{}}
	for id, tokens := range c.guests {
		allowed.Servers[id] = monitor.HostControl{
			Guests:   state.Enabled && tokens.power != nil,
			Consoles: state.Enabled && tokens.consoles != nil,
		}
	}
	for id := range c.dockers {
		allowed.Dockers[id] = state.Enabled
	}
	c.monitor.SetControl(allowed)
	return nil
}

// nasController returns nil when the owner does not allow control.
func (c *Control) nasController(connected NAS) (nas.Controller, error) {
	switch {
	case connected.TrueNAS != nil:
		var key truenas.Key
		if found, err := c.store.Setting(trueNASSetting, &key); err != nil || !found {
			return nil, err
		}
		controller, err := truenas.NewController(*connected.TrueNAS, key)
		if err != nil {
			return nil, err
		}
		return controller, nil
	case connected.Program != nil:
		var enabled bool
		if _, err := c.store.Setting(nasSetting, &enabled); err != nil || !enabled {
			return nil, err
		}
		key, err := c.nasKey()
		if err != nil {
			return nil, err
		}
		controller, err := linuxnas.NewController(*connected.Program, key)
		if err != nil {
			return nil, err
		}
		return controller, nil
	default:
		return nil, nil
	}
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
	info := Info{Enabled: c.nas != nil, TwoFactor: state.Enabled}
	if !c.hasProgram {
		return info, nil
	}
	key, err := c.nasKey()
	if err != nil {
		return Info{}, err
	}
	info.Commands, err = linuxnas.ControlCommands(key)
	return info, err
}

// nasKey creates the key when it is needed for the first time.
func (c *Control) nasKey() (string, error) {
	var key string
	if found, err := c.store.Setting(nasKeySetting, &key); found || err != nil {
		return key, err
	}
	key, err := linuxnas.NewKey()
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

// EnableTrueNAS tests the key before saving it. Load has to follow.
func (c *Control) EnableTrueNAS(ctx context.Context, connection truenas.Connection, key truenas.Key) error {
	if err := c.needTwoFactor(); err != nil {
		return err
	}
	controller, err := truenas.NewController(connection, key)
	if err != nil {
		return err
	}
	if err := controller.Test(ctx); err != nil {
		return err
	}
	return c.store.SaveSetting(trueNASSetting, key)
}

// EnableNAS tests the connection before saving the choice. Load has to follow.
func (c *Control) EnableNAS(ctx context.Context, nas *linuxnas.Connection) error {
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
	controller, err := linuxnas.NewController(*nas, key)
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

// DisableNAS also forgets the keys, so the old ones can never be used again.
// Load has to follow.
func (c *Control) DisableNAS() error {
	return errors.Join(c.store.DeleteSetting(nasSetting), c.store.DeleteSetting(nasKeySetting), c.store.DeleteSetting(trueNASSetting))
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
func (c *Control) PowerNAS(ctx context.Context, order nas.Order, address string) error {
	if err := c.needTwoFactor(); err != nil {
		return err
	}
	c.mu.Lock()
	controller := c.nas
	c.mu.Unlock()
	return c.do(ctx, controller, order, c.log.With("device", monitor.SourceNAS, "address", address))
}

// do needs two-factor login to be checked before.
func (c *Control) do(ctx context.Context, controller nas.Controller, order nas.Order, log *slog.Logger) error {
	if controller == nil {
		return ErrOff
	}
	ctx, cancel := context.WithTimeout(ctx, orderTimeout)
	defer cancel()
	err := controller.Do(ctx, order)
	log.Info("container control", "action", order.Action, "kind", order.Kind, "name", order.Name, "error", err)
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
