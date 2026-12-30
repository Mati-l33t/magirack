package control

import (
	"context"

	"github.com/Mati-l33t/magirack/internal/linuxnas"
	"github.com/Mati-l33t/magirack/internal/nas"
	"github.com/Mati-l33t/magirack/internal/store"
	"github.com/Mati-l33t/magirack/internal/truenas"
)

// nasControllers returns the NAS and Docker servers that the owner allows to
// control, by their number.
func (c *Control) nasControllers() (map[int]nas.Controller, error) {
	servers, err := c.store.NASServers()
	if err != nil {
		return nil, err
	}
	controllers := map[int]nas.Controller{}
	for _, server := range servers {
		if !server.Control.Allowed {
			continue
		}
		if controllers[server.ID], err = controllerFor(server); err != nil {
			return nil, err
		}
	}
	return controllers, nil
}

func controllerFor(server store.NASServer) (nas.Controller, error) {
	if server.Connection.Program != nil {
		return linuxnas.NewController(*server.Connection.Program, server.Control.Key)
	}
	if server.Connection.TrueNAS == nil {
		return nil, ErrNothing
	}
	var key truenas.Key
	if server.Control.TrueNAS != nil {
		key = *server.Control.TrueNAS
	}
	return truenas.NewController(*server.Connection.TrueNAS, key)
}

// nasServer creates the SSH key for control when it is needed for the first
// time. Every server has its own. It needs the lock to be held.
func (c *Control) nasServer(id int) (store.NASServer, error) {
	servers, err := c.store.NASServers()
	if err != nil {
		return store.NASServer{}, err
	}
	for _, server := range servers {
		if server.ID != id {
			continue
		}
		if server.Connection.Program != nil && server.Control.Key == "" {
			if server.Control.Key, err = linuxnas.NewKey(); err == nil {
				err = c.store.SaveNASControl(id, server.Control)
			}
		}
		return server, err
	}
	return store.NASServer{}, ErrNoServer
}

// NAS describes the state of a NAS or a Docker server for the settings page.
func (c *Control) NAS(id int) (Info, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	state, err := c.auth.TwoFactor()
	if err != nil {
		return Info{}, err
	}
	server, err := c.nasServer(id)
	if err != nil {
		return Info{}, err
	}
	info := Info{Enabled: server.Control.Allowed, TwoFactor: state.Enabled}
	if server.Connection.Program != nil {
		info.Commands, err = linuxnas.ControlCommands(server.Control.Key)
	}
	return info, err
}

// EnableNAS tests the connection before saving the choice. Only TrueNAS needs a
// code, with its key. Load has to follow.
func (c *Control) EnableNAS(ctx context.Context, id int, code string) error {
	if err := c.needTwoFactor(); err != nil {
		return err
	}
	c.mu.Lock()
	server, err := c.nasServer(id)
	c.mu.Unlock()
	if err != nil {
		return err
	}
	if server.Connection.TrueNAS != nil {
		key, err := truenas.ParseKey(code)
		if err != nil {
			return CodeError{err}
		}
		server.Control.TrueNAS = &key
	}
	controller, err := controllerFor(server)
	if err != nil {
		return err
	}
	if err := controller.Test(ctx); err != nil {
		return err
	}
	server.Control.Allowed = true
	return c.store.SaveNASControl(id, server.Control)
}

// DisableNAS also forgets the keys, so the old ones can never be used again.
// Load has to follow.
func (c *Control) DisableNAS(id int) error {
	return c.store.SaveNASControl(id, store.NASControl{})
}

// PowerNAS returns when the server has done what was asked, or has accepted it.
func (c *Control) PowerNAS(ctx context.Context, id int, order nas.Order, address string) error {
	if err := c.needTwoFactor(); err != nil {
		return err
	}
	c.mu.Lock()
	controller := c.nas[id]
	c.mu.Unlock()
	if controller == nil {
		return ErrOff
	}
	ctx, cancel := context.WithTimeout(ctx, orderTimeout)
	defer cancel()
	err := controller.Do(ctx, order)
	c.log.Info("container control", "connection", id, "address", address, "action", order.Action, "kind", order.Kind, "name", order.Name, "error", err)
	return err
}
