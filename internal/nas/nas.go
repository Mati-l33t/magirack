// Package nas describes a NAS the same way for every system that can run on it.
package nas

import (
	"context"
	"errors"
	"slices"
)

// Names of systems that this app treats in a special way.
const (
	OpenMediaVault = "OpenMediaVault"
	TrueNAS        = "TrueNAS"
	BackupServer   = "Proxmox Backup Server"
)

var (
	// ErrIdentity means that another server answers, or the same one after it was installed again.
	ErrIdentity     = errors.New("the server has another key or certificate than before")
	ErrUnauthorized = errors.New("the server does not accept the key of MagiRack")
	ErrUnreachable  = errors.New("the server does not answer")
	ErrReport       = errors.New("the server does not report its state")
)

// Client reads the state of a NAS.
type Client interface {
	// System is what runs on the NAS, or empty while only the server knows.
	System() string
	// Watch passes on reports until the context ends or the connection breaks.
	// The address is the one that answered.
	Watch(ctx context.Context, received func(address string, report Report)) error
}

// AppLogs is a client that also knows what the apps write.
type AppLogs interface {
	// AppLog returns the latest lines of an app, the newest one last.
	AppLog(ctx context.Context, name string) ([]LogLine, error)
}

// Controller starts and stops what runs on a NAS.
type Controller interface {
	// Test checks the connection and the rights without changing anything.
	Test(ctx context.Context) error
	// Do returns when the order is done, or when the server has accepted it.
	Do(ctx context.Context, order Order) error
}

const (
	KindContainer = "container"
	KindVM        = "vm"
	KindLXC       = "lxc"
)

// Actions have the same names as in Proxmox. To shut down asks the system to
// end by itself, while stop is like pulling the power cord.
var actions = []string{"start", "shutdown", "reboot", "stop"}

// RefusedError is the reason why the server did not do what was asked.
type RefusedError struct {
	Reason string
}

func (e RefusedError) Error() string {
	return e.Reason
}

// Order names one container or machine and what to do with it.
type Order struct {
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Action string `json:"action"`
}

func (o Order) Valid() bool {
	return slices.Contains([]string{KindContainer, KindVM, KindLXC}, o.Kind) && o.Name != "" && slices.Contains(actions, o.Action)
}
