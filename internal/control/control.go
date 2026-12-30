// Package control starts and stops guests, containers and virtual machines, opens
// the consoles of guests and makes backups of them.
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
	"github.com/Mati-l33t/magirack/internal/nas"
	"github.com/Mati-l33t/magirack/internal/proxmox"
	"github.com/Mati-l33t/magirack/internal/store"
)

// GuestAccess is something that Proxmox allows with a token of its own.
type GuestAccess int

const (
	GuestPower GuestAccess = iota
	GuestConsoles
	GuestBackups
)

const (
	// orderTimeout is long because Docker waits until a container has stopped.
	orderTimeout = 90 * time.Second
	openTimeout  = 15 * time.Second
)

var (
	ErrTwoFactor = errors.New("turn on two-factor login first")
	ErrOff       = errors.New("start and stop is turned off for this server")
	ErrNoConsole = errors.New("consoles are turned off")
	ErrNoServer  = errors.New("connect the server first")
	ErrNothing   = errors.New("there is nothing to start or stop on this server")
	ErrNoBackups = errors.New("making backups is turned off for this server")
	ErrSaving    = errors.New("a backup of it is already running")
)

// CodeError explains what is wrong with a code that the owner has pasted.
type CodeError struct{ error }

// Control remembers which servers may be controlled.
type Control struct {
	auth    *auth.Auth
	store   *store.Store
	monitor *monitor.Service
	log     *slog.Logger

	mu sync.Mutex
	// guests holds the tokens by the number of the Proxmox connection.
	guests map[int]tokens
	// nas holds the NAS and Docker servers that may be controlled, by their number.
	nas map[int]nas.Controller
	// closeConsoles ends every console that was opened since the last Load.
	closeConsoles context.CancelFunc
	open          context.Context

	// ordering is held while a backup is started, so that two orders cannot start the same one.
	ordering sync.Mutex
}

// tokens are nil for what the owner does not allow.
type tokens struct {
	power, consoles *proxmox.Token
	backups         *proxmox.BackupKey
}

func New(auth *auth.Auth, store *store.Store, monitor *monitor.Service, log *slog.Logger) *Control {
	open, closeConsoles := context.WithCancel(context.Background())
	return &Control{auth: auth, store: store, monitor: monitor, log: log, open: open, closeConsoles: closeConsoles}
}

// Load applies the saved settings and closes all consoles. Call it whenever a
// connection or two-factor login changes.
func (c *Control) Load() error {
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
			c.guests[server.ID] = tokens{server.Power, server.Consoles, server.Backups}
		}
	}
	if c.nas, err = c.nasControllers(); err != nil {
		return err
	}
	state, err := c.auth.TwoFactor()
	if err != nil {
		return err
	}
	allowed := monitor.Control{NAS: map[int]bool{}, Servers: map[int]monitor.HostControl{}}
	for id, tokens := range c.guests {
		access := monitor.HostControl{
			Guests:   state.Enabled && tokens.power != nil,
			Consoles: state.Enabled && tokens.consoles != nil,
		}
		if state.Enabled && tokens.backups != nil {
			access.Backups = tokens.backups.Storage
		}
		allowed.Servers[id] = access
	}
	for id := range c.nas {
		allowed.NAS[id] = state.Enabled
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
	// Storage is where new backups go.
	Storage string `json:"storage,omitempty"`
}

func (c *Control) Guests(server int, access GuestAccess) (Info, error) {
	state, err := c.auth.TwoFactor()
	info := Info{TwoFactor: state.Enabled}
	known := c.tokensOf(server)
	switch access {
	case GuestConsoles:
		info.Enabled = known.consoles != nil
	case GuestBackups:
		if info.Enabled = known.backups != nil; info.Enabled {
			info.Storage = known.backups.Storage
		}
	default:
		info.Enabled = known.power != nil
	}
	return info, err
}

func (c *Control) tokensOf(server int) tokens {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.guests[server]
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
	connection := watched.Path()
	switch access {
	case GuestConsoles:
		consoles, err := proxmox.NewConsoles(connection, token)
		if err != nil {
			return err
		}
		if err := consoles.Test(ctx); err != nil {
			return err
		}
		return c.store.SaveProxmoxConsoles(server, &token)
	case GuestBackups:
		storage, err := proxmox.FindBackupStorage(ctx, connection, token)
		if err != nil {
			return err
		}
		return c.store.SaveProxmoxBackups(server, &proxmox.BackupKey{Token: token, Storage: storage})
	default:
		controller, err := proxmox.NewController(connection, token)
		if err != nil {
			return err
		}
		if err := controller.Test(ctx); err != nil {
			return err
		}
		return c.store.SaveProxmoxPower(server, &token)
	}
}

// DisableGuests forgets a token. Load has to follow.
func (c *Control) DisableGuests(server int, access GuestAccess) error {
	switch access {
	case GuestConsoles:
		return c.store.SaveProxmoxConsoles(server, nil)
	case GuestBackups:
		return c.store.SaveProxmoxBackups(server, nil)
	default:
		return c.store.SaveProxmoxPower(server, nil)
	}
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
	token := c.tokensOf(guest.Server).power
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

// BackupGuest starts to save a guest. The monitor follows the task.
func (c *Control) BackupGuest(ctx context.Context, guest store.GuestKey, address string) error {
	if err := c.needTwoFactor(); err != nil {
		return err
	}
	key := c.tokensOf(guest.Server).backups
	if key == nil {
		return ErrNoBackups
	}
	watched, err := c.monitor.Guest(guest)
	if err != nil {
		return err
	}
	node, _, err := watched.LocateGuest(guest.Guest)
	if err != nil {
		return err
	}
	saver, err := proxmox.NewSaver(watched.Path(), *key)
	if err != nil {
		return err
	}
	c.ordering.Lock()
	defer c.ordering.Unlock()
	if watched.Saving(guest.Guest) {
		return ErrSaving
	}
	task, err := saver.Backup(ctx, node, guest.Guest)
	c.log.Info("guest backup", "server", node, "guest", guest.Guest, "storage", key.Storage, "address", address, "error", err)
	if err == nil {
		watched.FollowBackup(node, guest.Guest, task)
	}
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
