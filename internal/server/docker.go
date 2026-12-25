package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/Mati-l33t/magirack/internal/control"
	"github.com/Mati-l33t/magirack/internal/linuxnas"
	"github.com/Mati-l33t/magirack/internal/monitor"
	"github.com/Mati-l33t/magirack/internal/nas"
	"github.com/Mati-l33t/magirack/internal/store"
)

// SavedDockers returns the connected Docker servers by their number. They have
// the same key as the NAS, so the same commands prepare all of them.
func SavedDockers(database *store.Store) (map[int]nas.Client, error) {
	servers, err := database.DockerServers()
	if err != nil || len(servers) == 0 {
		return nil, err
	}
	var key string
	if _, err := database.Setting(NASKeySetting, &key); err != nil {
		return nil, err
	}
	clients := map[int]nas.Client{}
	for _, server := range servers {
		if clients[server.ID], err = linuxnas.New(server.Connection, key); err != nil {
			return nil, err
		}
	}
	return clients, nil
}

type dockerInfo struct {
	ID        int      `json:"id"`
	Addresses []string `json:"addresses"`
	// System, Name and Version are empty until the first report.
	System  string           `json:"system"`
	Name    string           `json:"name"`
	Version string           `json:"version"`
	Problem *monitor.Problem `json:"problem"`
}

func (s *Server) dockers(w http.ResponseWriter, _ *http.Request) {
	key, err := s.nasKey()
	if err != nil {
		s.internalError(w, err)
		return
	}
	var info struct {
		Commands string       `json:"commands"`
		Servers  []dockerInfo `json:"servers"`
	}
	if info.Commands, err = linuxnas.SetupCommands(key); err != nil {
		s.internalError(w, err)
		return
	}
	servers, err := s.Store.DockerServers()
	if err != nil {
		s.internalError(w, err)
		return
	}
	info.Servers = []dockerInfo{}
	for _, server := range servers {
		entry := dockerInfo{ID: server.ID, Addresses: server.Connection.Addresses}
		if current := s.Monitor.Docker(server.ID); current != nil {
			entry.System, entry.Name, entry.Version, entry.Problem = current.System, current.Name, current.Version, current.Problem
		}
		info.Servers = append(info.Servers, entry)
	}
	s.reply(w, http.StatusOK, info)
}

// connectDocker adds a server, or finds one again that was connected before.
func (s *Server) connectDocker(w http.ResponseWriter, r *http.Request) {
	connection, client, ok := s.program(w, r)
	if !ok {
		return
	}
	var program linuxnas.Connection
	if _, err := s.Store.Setting(NASSetting, &program); err != nil {
		s.internalError(w, err)
		return
	}
	if program.HostKey == connection.HostKey {
		if isCopy(connection, program, s.Monitor.NAS()) {
			s.reply(w, http.StatusConflict, sameKey("the NAS"))
		} else {
			s.reply(w, http.StatusConflict, failure{"This server is already connected as the NAS, and its containers are shown there."})
		}
		return
	}
	if other, err := s.dockerWithKey(connection.HostKey); err != nil {
		s.internalError(w, err)
		return
	} else if other != nil && isCopy(connection, other.Connection, s.Monitor.Docker(other.ID)) {
		s.reply(w, http.StatusConflict, sameKey(s.dockerName(other.ID)))
		return
	}
	id, err := s.Store.ConnectDocker(connection)
	if err != nil {
		s.internalError(w, err)
		return
	}
	s.Monitor.ConnectDocker(id, client)
	if err := s.LoadControl(); err != nil {
		s.internalError(w, err)
		return
	}
	s.reply(w, http.StatusOK, struct {
		ID int `json:"id"`
	}{id})
}

// dockerWithKey returns nil when no connected Docker server has this host key.
func (s *Server) dockerWithKey(hostKey string) (*store.DockerServer, error) {
	servers, err := s.Store.DockerServers()
	if err != nil {
		return nil, err
	}
	for _, server := range servers {
		if server.Connection.HostKey == hostKey {
			return &server, nil
		}
	}
	return nil, nil
}

func (s *Server) dockerName(id int) string {
	if current := s.Monitor.Docker(id); current != nil && current.Name != "" {
		return current.Name
	}
	return "a Docker server"
}

// isCopy tells whether a server with the host key of a connected one is another
// server. Copies of a virtual machine have the same key, and one would take the
// place of the other. When the connected one no longer answers, it has only moved.
func isCopy(server, connected linuxnas.Connection, state *monitor.NAS) bool {
	return !server.Shares(connected) && state != nil && state.Problem == nil
}

func sameKey(other string) failure {
	return failure{"This server has the same SSH host key as " + other + ", which answers at another address. It is probably a copy. " +
		"Give it a key of its own with \"rm /etc/ssh/ssh_host_* && ssh-keygen -A && systemctl restart ssh\" and run the commands again."}
}

func (s *Server) disconnectDocker(w http.ResponseWriter, _ *http.Request, id int) {
	if err := errors.Join(s.Store.DisconnectDocker(id), s.forgetKey(), s.LoadControl()); err != nil {
		s.internalError(w, err)
		return
	}
	s.Monitor.DisconnectDocker(id)
	w.WriteHeader(http.StatusNoContent)
}

// withDocker finds the Docker server that the address names.
func (s *Server) withDocker(next func(w http.ResponseWriter, r *http.Request, id int)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.Atoi(r.PathValue("server"))
		if err != nil || s.Monitor.Docker(id) == nil {
			s.reply(w, http.StatusNotFound, failure{monitor.ErrUnknownDocker.Error()})
			return
		}
		next(w, r, id)
	}
}

func (s *Server) dockerControl(w http.ResponseWriter, _ *http.Request, id int) {
	s.controlInfo(w, func() (control.Info, error) { return s.Control.Docker(id) })
}

func (s *Server) enableDockerControl(w http.ResponseWriter, r *http.Request, id int) {
	s.enableControl(w, r, func(ctx context.Context) error { return s.Control.EnableDocker(ctx, id) })
}

func (s *Server) disableDockerControl(w http.ResponseWriter, _ *http.Request, id int) {
	s.changeControl(w, s.Control.DisableDocker(id))
}

func (s *Server) powerDocker(w http.ResponseWriter, r *http.Request, id int) {
	s.powerItem(w, r, func(ctx context.Context, order nas.Order) error {
		return s.Control.PowerDocker(ctx, id, order, s.clientAddress(r))
	})
}
