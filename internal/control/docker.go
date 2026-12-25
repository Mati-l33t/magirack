package control

import (
	"context"
	"strconv"

	"github.com/Mati-l33t/magirack/internal/linuxnas"
	"github.com/Mati-l33t/magirack/internal/monitor"
	"github.com/Mati-l33t/magirack/internal/nas"
	"github.com/Mati-l33t/magirack/internal/store"
)

func (c *Control) dockerControllers() (map[int]nas.Controller, error) {
	servers, err := c.store.DockerServers()
	if err != nil {
		return nil, err
	}
	controllers := map[int]nas.Controller{}
	for _, server := range servers {
		if !server.Control {
			continue
		}
		if controllers[server.ID], err = linuxnas.NewController(server.Connection, server.ControlKey); err != nil {
			return nil, err
		}
	}
	return controllers, nil
}

// dockerServer creates the key for control when it is needed for the first
// time. Every server has its own. It needs the lock to be held.
func (c *Control) dockerServer(id int) (store.DockerServer, error) {
	servers, err := c.store.DockerServers()
	if err != nil {
		return store.DockerServer{}, err
	}
	for _, server := range servers {
		if server.ID != id {
			continue
		}
		if server.ControlKey == "" {
			if server.ControlKey, err = linuxnas.NewKey(); err == nil {
				err = c.store.SaveDockerControl(id, server.ControlKey, false)
			}
		}
		return server, err
	}
	return store.DockerServer{}, ErrNoServer
}

// Docker describes the state of a Docker server for the settings page.
func (c *Control) Docker(id int) (Info, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	state, err := c.auth.TwoFactor()
	if err != nil {
		return Info{}, err
	}
	server, err := c.dockerServer(id)
	if err != nil {
		return Info{}, err
	}
	info := Info{Enabled: server.Control, TwoFactor: state.Enabled}
	info.Commands, err = linuxnas.ControlCommands(server.ControlKey)
	return info, err
}

// EnableDocker tests the connection before saving the choice. Load has to follow.
func (c *Control) EnableDocker(ctx context.Context, id int) error {
	if err := c.needTwoFactor(); err != nil {
		return err
	}
	c.mu.Lock()
	server, err := c.dockerServer(id)
	c.mu.Unlock()
	if err != nil {
		return err
	}
	controller, err := linuxnas.NewController(server.Connection, server.ControlKey)
	if err != nil {
		return err
	}
	if err := controller.Test(ctx); err != nil {
		return err
	}
	return c.store.SaveDockerControl(id, server.ControlKey, true)
}

// DisableDocker also forgets the key, so the old one can never be used again.
// Load has to follow.
func (c *Control) DisableDocker(id int) error {
	return c.store.SaveDockerControl(id, "", false)
}

// PowerDocker returns when the server has done what was asked.
func (c *Control) PowerDocker(ctx context.Context, id int, order nas.Order, address string) error {
	if err := c.needTwoFactor(); err != nil {
		return err
	}
	c.mu.Lock()
	controller := c.dockers[id]
	c.mu.Unlock()
	return c.do(ctx, controller, order, c.log.With("device", monitor.SourceDocker+strconv.Itoa(id), "address", address))
}
