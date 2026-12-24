package server

import (
	"context"
	"errors"
	"math"
	"net/http"
	"time"

	"github.com/Mati-l33t/magirack/internal/monitor"
	"github.com/Mati-l33t/magirack/internal/omv"
	"github.com/Mati-l33t/magirack/internal/store"
)

const (
	// NASSetting is where the OpenMediaVault connection is saved.
	NASSetting = "openmediavault"
	// NASKeySetting holds the private SSH key for it.
	NASKeySetting = "openmediavault-key"

	nasTestTimeout = 25 * time.Second

	logLines     = 500
	mostLogLines = 5000
	leastSerious = 7
)

// nasInfo never contains the private key.
type nasInfo struct {
	Connected bool `json:"connected"`
	// Commands prepare the server. They contain the public key.
	Commands  string           `json:"commands"`
	Addresses []string         `json:"addresses"`
	Name      string           `json:"name"`
	Version   string           `json:"version"`
	Problem   *monitor.Problem `json:"problem"`
}

func (s *Server) nas(w http.ResponseWriter, _ *http.Request) {
	key, err := s.nasKey()
	if err != nil {
		s.internalError(w, err)
		return
	}
	info := nasInfo{Addresses: []string{}}
	if info.Commands, err = omv.SetupCommands(key); err != nil {
		s.internalError(w, err)
		return
	}
	var saved omv.Connection
	if info.Connected, err = s.Store.Setting(NASSetting, &saved); err != nil {
		s.internalError(w, err)
		return
	}
	info.Addresses = append(info.Addresses, saved.Addresses...)
	if current := s.Monitor.NAS(); current != nil {
		info.Name, info.Version, info.Problem = current.Name, current.Version, current.Problem
	}
	s.reply(w, http.StatusOK, info)
}

// nasKey creates the key when it is needed for the first time.
func (s *Server) nasKey() (string, error) {
	s.keyMu.Lock()
	defer s.keyMu.Unlock()
	var key string
	if found, err := s.Store.Setting(NASKeySetting, &key); found || err != nil {
		return key, err
	}
	key, err := omv.NewKey()
	if err != nil {
		return "", err
	}
	return key, s.Store.SaveSetting(NASKeySetting, key)
}

// connectNAS waits for the first report before saving the connection.
func (s *Server) connectNAS(w http.ResponseWriter, r *http.Request) {
	var form struct{ Code string }
	if !s.readForm(w, r, &form) {
		return
	}
	connection, err := omv.ParseCode(form.Code)
	if err != nil {
		s.reply(w, http.StatusBadRequest, failure{err.Error()})
		return
	}
	key, err := s.nasKey()
	if err != nil {
		s.internalError(w, err)
		return
	}
	client, err := omv.New(connection, key)
	if err != nil {
		s.internalError(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), nasTestTimeout)
	defer cancel()
	works := false
	err = client.Watch(ctx, func(string, omv.Report) {
		works = true
		cancel()
	})
	if !works {
		s.Log.Warn("connecting to OpenMediaVault failed", "error", err)
		s.reply(w, http.StatusBadGateway, failure{explainNAS(err)})
		return
	}
	var before omv.Connection
	if _, err := s.Store.Setting(NASSetting, &before); err != nil {
		s.internalError(w, err)
		return
	}
	if before.HostKey != connection.HostKey {
		if err := errors.Join(s.Control.DisableNAS(), s.Logbook.Forget()); err != nil {
			s.internalError(w, err)
			return
		}
	}
	if err := s.Store.SaveSetting(NASSetting, connection); err != nil {
		s.internalError(w, err)
		return
	}
	s.Monitor.ConnectNAS(client)
	if err := s.LoadControl(); err != nil {
		s.internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func explainNAS(err error) string {
	switch {
	case errors.Is(err, omv.ErrHostKey):
		return "Another server answers at this address. Run the commands again on the right one."
	case errors.Is(err, omv.ErrUnauthorized):
		return "The server does not accept the key. Turn on public key authentication in OpenMediaVault under Services, SSH, and run the commands again."
	case errors.Is(err, omv.ErrReport):
		return "The report script does not work. Run the commands again and look for error messages."
	default:
		return "The server does not answer over SSH. Check in OpenMediaVault under Services, SSH that it is enabled, and check the firewall."
	}
}

func (s *Server) disconnectNAS(w http.ResponseWriter, _ *http.Request) {
	// The key goes too, so an old server can never be read again.
	if err := errors.Join(s.Control.DisableNAS(), s.Store.DeleteSetting(NASSetting), s.Store.DeleteSetting(NASKeySetting), s.LoadControl()); err != nil {
		s.internalError(w, err)
		return
	}
	s.Monitor.ConnectNAS(nil)
	if err := s.Logbook.Forget(); err != nil {
		s.internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// nasLog returns the newest lines of the system log, or those before a time.
func (s *Server) nasLog(w http.ResponseWriter, r *http.Request) {
	lines, err := s.Logbook.Lines(logQuery(r))
	s.recorded(w, lines, err)
}

// logQuery reads which part of a log the browser wants.
func logQuery(r *http.Request) store.LogQuery {
	return store.LogQuery{
		Before: number(r, "before", math.MaxInt64),
		Level:  int(number(r, "level", leastSerious)),
		Search: r.URL.Query().Get("search"),
		Limit:  int(min(max(number(r, "limit", logLines), 1), mostLogLines)),
	}
}

// nasStops lists when the NAS went down, and why if the log tells.
func (s *Server) nasStops(w http.ResponseWriter, _ *http.Request) {
	stops, err := s.Logbook.Stops()
	s.recorded(w, stops, err)
}
