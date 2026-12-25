package server

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/Mati-l33t/magirack/internal/certificate"
	"github.com/Mati-l33t/magirack/internal/linuxnas"
	"github.com/Mati-l33t/magirack/internal/monitor"
	"github.com/Mati-l33t/magirack/internal/nas"
	"github.com/Mati-l33t/magirack/internal/store"
	"github.com/Mati-l33t/magirack/internal/truenas"
)

const (
	// NASSetting is where the connection to a NAS with the program of MagiRack is
	// saved. At first there was only OpenMediaVault.
	NASSetting = "openmediavault"
	// NASKeySetting holds the private SSH key for it and for the Docker servers.
	NASKeySetting = "openmediavault-key"
	// TrueNASSetting is where the connection to TrueNAS is saved, with its key. Only one NAS is connected at a time.
	TrueNASSetting = "truenas"

	nasTestTimeout = 25 * time.Second

	logLines     = 500
	mostLogLines = 5000
	leastSerious = 7
)

// nasInfo never contains a private key.
type nasInfo struct {
	Connected bool `json:"connected"`
	// TrueNAS is true when it is read over its API, without a program on the server.
	TrueNAS bool `json:"trueNAS"`
	// Commands prepare the server. They contain the public key.
	Commands  string   `json:"commands"`
	Addresses []string `json:"addresses"`
	// User and Fingerprint are only known for TrueNAS.
	User        string `json:"user"`
	Fingerprint string `json:"fingerprint"`
	// System is empty until the server has answered.
	System  string           `json:"system"`
	Name    string           `json:"name"`
	Version string           `json:"version"`
	Problem *monitor.Problem `json:"problem"`
}

// SavedNAS returns nil when no NAS is connected.
func SavedNAS(database *store.Store) (nas.Client, error) {
	var api truenas.Connection
	if found, err := database.Setting(TrueNASSetting, &api); err != nil {
		return nil, err
	} else if found {
		return truenas.New(api)
	}
	var connection linuxnas.Connection
	if found, err := database.Setting(NASSetting, &connection); err != nil || !found {
		return nil, err
	}
	var key string
	if _, err := database.Setting(NASKeySetting, &key); err != nil {
		return nil, err
	}
	return linuxnas.New(connection, key)
}

func (s *Server) nas(w http.ResponseWriter, _ *http.Request) {
	info := nasInfo{Addresses: []string{}}
	if err := s.describeNAS(&info); err != nil {
		s.internalError(w, err)
		return
	}
	if current := s.Monitor.NAS(); current != nil {
		info.System, info.Name, info.Version, info.Problem = current.System, current.Name, current.Version, current.Problem
	}
	s.reply(w, http.StatusOK, info)
}

func (s *Server) describeNAS(info *nasInfo) error {
	key, err := s.nasKey()
	if err != nil {
		return err
	}
	if info.Commands, err = linuxnas.SetupCommands(key); err != nil {
		return err
	}
	var api truenas.Connection
	if info.TrueNAS, err = s.Store.Setting(TrueNASSetting, &api); err != nil {
		return err
	}
	if info.TrueNAS {
		info.Connected, info.User, info.Fingerprint = true, api.User, api.Fingerprint
		info.Addresses = append(info.Addresses, strings.TrimSuffix(strings.TrimPrefix(api.URL, "https://"), ":443"))
		return nil
	}
	var saved linuxnas.Connection
	info.Connected, err = s.Store.Setting(NASSetting, &saved)
	info.Addresses = append(info.Addresses, saved.Addresses...)
	return err
}

// nasKey creates the key when it is needed for the first time.
func (s *Server) nasKey() (string, error) {
	s.keyMu.Lock()
	defer s.keyMu.Unlock()
	var key string
	if found, err := s.Store.Setting(NASKeySetting, &key); found || err != nil {
		return key, err
	}
	key, err := linuxnas.NewKey()
	if err != nil {
		return "", err
	}
	return key, s.Store.SaveSetting(NASKeySetting, key)
}

// forgetKey makes sure that a server from before can never be read again, once
// nothing that is connected needs the key.
func (s *Server) forgetKey() error {
	var program linuxnas.Connection
	connected, err := s.Store.Setting(NASSetting, &program)
	if err != nil || connected {
		return err
	}
	if servers, err := s.Store.DockerServers(); err != nil || len(servers) > 0 {
		return err
	}
	return s.Store.DeleteSetting(NASKeySetting)
}

// program reads the code from the setup commands and tests the connection. It
// has replied when it returns false.
func (s *Server) program(w http.ResponseWriter, r *http.Request) (connection linuxnas.Connection, client nas.Client, ok bool) {
	var form struct{ Code string }
	if !s.readForm(w, r, &form) {
		return connection, nil, false
	}
	connection, err := linuxnas.ParseCode(form.Code)
	if err != nil {
		s.reply(w, http.StatusBadRequest, failure{err.Error()})
		return connection, nil, false
	}
	key, err := s.nasKey()
	if err != nil {
		s.internalError(w, err)
		return connection, nil, false
	}
	if client, err = linuxnas.New(connection, key); err != nil {
		s.internalError(w, err)
		return connection, nil, false
	}
	if err := testNAS(r.Context(), client); err != nil {
		s.Log.Warn("connecting to a server over SSH failed", "error", err)
		s.reply(w, http.StatusBadGateway, failure{explainNAS(err)})
		return connection, nil, false
	}
	return connection, client, true
}

// connectNAS connects a server with the program of MagiRack.
func (s *Server) connectNAS(w http.ResponseWriter, r *http.Request) {
	connection, client, ok := s.program(w, r)
	if !ok {
		return
	}
	if other, err := s.dockerWithKey(connection.HostKey); err != nil {
		s.internalError(w, err)
		return
	} else if other != nil {
		if isCopy(connection, other.Connection, s.Monitor.Docker(other.ID)) {
			s.reply(w, http.StatusConflict, sameKey(s.dockerName(other.ID)))
		} else {
			s.reply(w, http.StatusConflict, failure{"This server is already connected as a Docker server. Disconnect it there first."})
		}
		return
	}
	var before linuxnas.Connection
	if _, err := s.Store.Setting(NASSetting, &before); err != nil {
		s.internalError(w, err)
		return
	}
	s.changeNAS(w, client, before.HostKey == connection.HostKey,
		s.Store.SaveSetting(NASSetting, connection), s.Store.DeleteSetting(TrueNASSetting))
}

// trueNASForm has either the code from the setup commands or the details.
type trueNASForm struct {
	Code string

	Address string
	User    string
	Key     string
	// Fingerprint is the certificate that the owner has checked.
	Fingerprint string
}

func (f trueNASForm) connection() (truenas.Connection, error) {
	if f.Code != "" {
		return truenas.ParseCode(f.Code)
	}
	address, err := truenas.ParseAddress(f.Address)
	return truenas.Connection{
		URL: address, User: strings.TrimSpace(f.User), Key: strings.TrimSpace(f.Key), Fingerprint: f.Fingerprint,
	}, err
}

// connectTrueNAS connects a server over its own API.
func (s *Server) connectTrueNAS(w http.ResponseWriter, r *http.Request) {
	var form trueNASForm
	if !s.readForm(w, r, &form) {
		return
	}
	connection, err := form.connection()
	if err != nil {
		s.reply(w, http.StatusBadRequest, failure{err.Error()})
		return
	}
	client, err := truenas.New(connection)
	if err != nil {
		s.reply(w, http.StatusBadRequest, failure{err.Error()})
		return
	}
	if connection.Fingerprint == "" {
		fingerprint, trusted, err := certificate.Probe(r.Context(), connection.URL)
		if err != nil {
			s.reply(w, http.StatusBadGateway, failure{explainTrueNAS(nas.ErrUnreachable)})
			return
		}
		if !trusted {
			s.reply(w, http.StatusConflict, certificateQuestion{"check the certificate", fingerprint})
			return
		}
	}
	if err := testNAS(r.Context(), client); err != nil {
		s.Log.Warn("connecting to TrueNAS failed", "error", err)
		s.reply(w, http.StatusBadGateway, failure{explainTrueNAS(err)})
		return
	}
	var before truenas.Connection
	if _, err := s.Store.Setting(TrueNASSetting, &before); err != nil {
		s.internalError(w, err)
		return
	}
	// The key for the other systems goes too, so an old server can never be read again.
	s.changeNAS(w, client, before.URL == connection.URL,
		s.Store.SaveSetting(TrueNASSetting, connection), s.Store.DeleteSetting(NASSetting), s.forgetKey())
}

// testNAS waits for the first report.
func testNAS(ctx context.Context, client nas.Client) error {
	ctx, cancel := context.WithTimeout(ctx, nasTestTimeout)
	defer cancel()
	works := false
	err := client.Watch(ctx, func(string, nas.Report) {
		works = true
		cancel()
	})
	if works {
		return nil
	}
	return err
}

// changeNAS starts to follow the NAS that was just saved. The log and the right
// to control belong to the server from before, unless it is the same one.
func (s *Server) changeNAS(w http.ResponseWriter, client nas.Client, same bool, saved ...error) {
	err := errors.Join(saved...)
	if err == nil && !same {
		err = errors.Join(s.Control.DisableNAS(), s.Logbook.Forget())
	}
	if err != nil {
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
	case errors.Is(err, nas.ErrIdentity):
		return "Another server answers at this address. Run the commands again on the right one."
	case errors.Is(err, nas.ErrUnauthorized):
		return "The server does not accept the key. Allow public key authentication for SSH, in OpenMediaVault under Services, SSH, and run the commands again."
	case errors.Is(err, nas.ErrReport):
		return "The report program does not work. Run the commands again and look for error messages."
	default:
		return "The server does not answer over SSH. Check that SSH is on, in OpenMediaVault under Services, SSH, and check the firewall."
	}
}

func explainTrueNAS(err error) string {
	switch {
	case errors.Is(err, nas.ErrIdentity):
		return "The certificate does not match. Run the commands again on the right server."
	case errors.Is(err, nas.ErrUnauthorized):
		return "TrueNAS does not accept this key. Check the user name and the key, and that the key has not expired."
	case errors.Is(err, truenas.ErrOld):
		return "This TrueNAS is too old. MagiRack needs version 25.10 or newer."
	case errors.Is(err, nas.ErrReport):
		return "The key works, but it may not read anything. The user needs the role Readonly Admin."
	default:
		return "TrueNAS does not answer at this address. Check the address, the port and the firewall."
	}
}

func (s *Server) disconnectNAS(w http.ResponseWriter, _ *http.Request) {
	// The keys go too, so an old server can never be read again.
	err := errors.Join(
		s.Control.DisableNAS(), s.Store.DeleteSetting(TrueNASSetting), s.Store.DeleteSetting(NASSetting),
		s.forgetKey(), s.LoadControl(),
	)
	if err != nil {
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

// nasAppLog returns the newest lines of an app, or those before a time.
func (s *Server) nasAppLog(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), nasTestTimeout)
	defer cancel()
	lines, err := s.Monitor.NASAppLog(ctx, r.PathValue("app"))
	if err != nil {
		s.Log.Error("reading the log of an app", "error", err)
		s.reply(w, http.StatusBadGateway, failure{"The NAS does not send the log at the moment"})
		return
	}
	s.reply(w, http.StatusOK, choose(lines, logQuery(r)))
}

// choose does what the database does for the logs that are saved.
func choose(lines []nas.LogLine, query store.LogQuery) []nas.LogLine {
	search := strings.ToLower(query.Search)
	chosen := []nas.LogLine{}
	for _, line := range lines {
		if line.Time < query.Before && line.Level <= query.Level &&
			(strings.Contains(strings.ToLower(line.Text), search) || strings.Contains(strings.ToLower(line.Source), search)) {
			chosen = append(chosen, line)
		}
	}
	return chosen[max(0, len(chosen)-query.Limit):]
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
