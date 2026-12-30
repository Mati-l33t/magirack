package server

import (
	"cmp"
	"context"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Mati-l33t/magirack/internal/certificate"
	"github.com/Mati-l33t/magirack/internal/control"
	"github.com/Mati-l33t/magirack/internal/linuxnas"
	"github.com/Mati-l33t/magirack/internal/monitor"
	"github.com/Mati-l33t/magirack/internal/nas"
	"github.com/Mati-l33t/magirack/internal/pbs"
	"github.com/Mati-l33t/magirack/internal/store"
	"github.com/Mati-l33t/magirack/internal/truenas"
)

const (
	// nasKeySetting holds the private SSH key for reading. All servers with the
	// program of MagiRack have the same one, so the same commands prepare them.
	nasKeySetting = "nas-key"

	nasTestTimeout = 25 * time.Second
	// A server for backups looks into every one of them for its list.
	backupsTimeout = time.Minute

	logLines     = 500
	mostLogLines = 5000
	leastSerious = 7
)

// SavedNAS returns the connected NAS and Docker servers.
func SavedNAS(database *store.Store) ([]monitor.NASDevice, error) {
	servers, err := database.NASServers()
	if err != nil || len(servers) == 0 {
		return nil, err
	}
	var key string
	if _, err := database.Setting(nasKeySetting, &key); err != nil {
		return nil, err
	}
	var devices []monitor.NASDevice
	for _, server := range servers {
		client, err := clientFor(server.Connection, key)
		if err != nil {
			return nil, err
		}
		devices = append(devices, monitor.NASDevice{ID: server.ID, Kind: server.Kind, Client: client})
	}
	return devices, nil
}

func clientFor(connection store.NASConnection, key string) (nas.Client, error) {
	switch {
	case connection.TrueNAS != nil:
		return truenas.New(*connection.TrueNAS)
	case connection.Backup != nil:
		return pbs.New(*connection.Backup)
	default:
		return linuxnas.New(*connection.Program, key)
	}
}

// nasInfo never contains a private key.
type nasInfo struct {
	ID   int           `json:"id"`
	Kind store.NASKind `json:"kind"`
	// TrueNAS is true when it is read over its API, without a program on the server.
	TrueNAS bool `json:"trueNAS"`
	// Backup is true for a Proxmox Backup Server.
	Backup    bool     `json:"backup"`
	Addresses []string `json:"addresses"`
	// User and Fingerprint are only known for a server that is read over its API.
	User        string `json:"user"`
	Fingerprint string `json:"fingerprint"`
	// System, Name and Version are empty until the first report.
	System  string           `json:"system"`
	Name    string           `json:"name"`
	Version string           `json:"version"`
	Problem *monitor.Problem `json:"problem"`
}

func (s *Server) nasServers(w http.ResponseWriter, _ *http.Request) {
	key, err := s.nasKey()
	if err != nil {
		s.internalError(w, err)
		return
	}
	var info struct {
		// Commands prepare a server. They contain the public key.
		Commands string    `json:"commands"`
		Servers  []nasInfo `json:"servers"`
	}
	if info.Commands, err = linuxnas.SetupCommands(key); err != nil {
		s.internalError(w, err)
		return
	}
	servers, err := s.Store.NASServers()
	if err != nil {
		s.internalError(w, err)
		return
	}
	info.Servers = []nasInfo{}
	for _, server := range servers {
		info.Servers = append(info.Servers, s.describeNAS(server))
	}
	s.reply(w, http.StatusOK, info)
}

func (s *Server) describeNAS(server store.NASServer) nasInfo {
	info := nasInfo{ID: server.ID, Kind: server.Kind}
	address, fingerprint := server.Connection.API()
	info.Fingerprint = fingerprint
	info.Addresses = []string{strings.TrimSuffix(strings.TrimPrefix(address, "https://"), ":443")}
	switch connection := server.Connection; {
	case connection.TrueNAS != nil:
		info.TrueNAS, info.User = true, connection.TrueNAS.User
	case connection.Backup != nil:
		info.Backup, info.User = true, connection.Backup.TokenID
	default:
		info.Addresses = connection.Program.Addresses
	}
	if current := s.Monitor.NAS(server.ID); current != nil {
		info.System, info.Name, info.Version, info.Problem = current.System, current.Name, current.Version, current.Problem
	}
	return info
}

// nasKey creates the key when it is needed for the first time.
func (s *Server) nasKey() (string, error) {
	s.keyMu.Lock()
	defer s.keyMu.Unlock()
	var key string
	if found, err := s.Store.Setting(nasKeySetting, &key); found || err != nil {
		return key, err
	}
	key, err := linuxnas.NewKey()
	if err != nil {
		return "", err
	}
	return key, s.Store.SaveSetting(nasKeySetting, key)
}

// forgetKey makes sure that a server from before can never be read again, once
// nothing that is connected needs the key.
func (s *Server) forgetKey() error {
	servers, err := s.Store.NASServers()
	if err != nil {
		return err
	}
	for _, server := range servers {
		if server.Connection.Program != nil {
			return nil
		}
	}
	return s.Store.DeleteSetting(nasKeySetting)
}

// connectedNAS returns nil when no connected server fits.
func (s *Server) connectedNAS(fits func(store.NASServer) bool) (*store.NASServer, error) {
	servers, err := s.Store.NASServers()
	if err != nil {
		return nil, err
	}
	for _, server := range servers {
		if fits(server) {
			return &server, nil
		}
	}
	return nil, nil
}

// connectNAS adds a server with the program of MagiRack, or finds one again
// that was connected before.
func (s *Server) connectNAS(w http.ResponseWriter, r *http.Request) {
	var form struct {
		Code string
		Kind store.NASKind
		// Server is the number of a connected server that this one replaces.
		Server *int
	}
	if !s.readForm(w, r, &form) {
		return
	}
	if form.Kind != store.KindNAS && form.Kind != store.KindDocker {
		s.reply(w, http.StatusBadRequest, failure{"this kind of server is not known"})
		return
	}
	program, err := linuxnas.ParseCode(form.Code)
	if err != nil {
		s.reply(w, http.StatusBadRequest, failure{err.Error()})
		return
	}
	key, err := s.nasKey()
	if err != nil {
		s.internalError(w, err)
		return
	}
	client, err := linuxnas.New(program, key)
	if err != nil {
		s.internalError(w, err)
		return
	}
	if err := testNAS(r.Context(), client); err != nil {
		s.Log.Warn("connecting to a server over SSH failed", "error", err)
		s.reply(w, http.StatusBadGateway, failure{explainNAS(err)})
		return
	}
	connection := store.NASConnection{Program: &program}
	other, err := s.connectedNAS(func(server store.NASServer) bool { return server.Connection.Identity() == connection.Identity() })
	switch {
	case err != nil:
		s.internalError(w, err)
	case other != nil && isCopy(program, *other.Connection.Program, s.Monitor.NAS(other.ID)):
		s.reply(w, http.StatusConflict, sameKey(s.nasName(*other)))
	case other != nil && other.Kind != form.Kind:
		s.reply(w, http.StatusConflict, failure{"This server is already connected as " + kindName(other.Kind) + ". Disconnect it there first."})
	case form.Server != nil:
		s.moveNAS(w, *form.Server, form.Kind, connection, client)
	default:
		s.addNAS(w, form.Kind, connection, client)
	}
}

func kindName(kind store.NASKind) string {
	if kind == store.KindDocker {
		return "a Docker server"
	}
	return "a NAS"
}

func (s *Server) nasName(server store.NASServer) string {
	if current := s.Monitor.NAS(server.ID); current != nil {
		return cmp.Or(current.Name, kindName(server.Kind))
	}
	return kindName(server.Kind)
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

// trueNASForm has either the code from the setup commands or the details.
type trueNASForm struct {
	Code string

	Address string
	User    string
	Key     string
	// Fingerprint is the certificate that the owner has checked.
	Fingerprint string

	// Server is the number of a connected server that this one replaces.
	Server *int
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
	api, err := form.connection()
	if err != nil {
		s.reply(w, http.StatusBadRequest, failure{err.Error()})
		return
	}
	client, err := truenas.New(api)
	if err != nil {
		s.reply(w, http.StatusBadRequest, failure{err.Error()})
		return
	}
	s.connectAPI(w, r, store.NASConnection{TrueNAS: &api}, client, form.Server, explainTrueNAS)
}

// backupForm has either the code from the setup commands or the details.
type backupForm struct {
	Code string

	Address string
	TokenID string
	Secret  string
	// Fingerprint is the certificate that the owner has checked.
	Fingerprint string

	// Server is the number of a connected server that this one replaces.
	Server *int
}

func (f backupForm) connection() (pbs.Connection, error) {
	if f.Code != "" {
		return pbs.ParseCode(f.Code)
	}
	address, err := pbs.ParseAddress(f.Address)
	return pbs.Connection{
		URL: address, TokenID: strings.TrimSpace(f.TokenID), Secret: strings.TrimSpace(f.Secret), Fingerprint: f.Fingerprint,
	}, err
}

// connectBackupServer connects a Proxmox Backup Server.
func (s *Server) connectBackupServer(w http.ResponseWriter, r *http.Request) {
	var form backupForm
	if !s.readForm(w, r, &form) {
		return
	}
	api, err := form.connection()
	if err != nil {
		s.reply(w, http.StatusBadRequest, failure{err.Error()})
		return
	}
	client, err := pbs.New(api)
	if err != nil {
		s.reply(w, http.StatusBadRequest, failure{err.Error()})
		return
	}
	s.connectAPI(w, r, store.NASConnection{Backup: &api}, client, form.Server, explainBackupServer)
}

// connectAPI tests and saves a server with an API of its own. Without a
// fingerprint, the owner first has to look at a certificate that nobody has signed.
func (s *Server) connectAPI(w http.ResponseWriter, r *http.Request, connection store.NASConnection, client nas.Client, replaces *int, explain func(error) string) {
	if address, fingerprint := connection.API(); fingerprint == "" {
		fingerprint, trusted, err := certificate.Probe(r.Context(), address)
		if err != nil {
			s.reply(w, http.StatusBadGateway, failure{explain(nas.ErrUnreachable)})
			return
		}
		if !trusted {
			s.reply(w, http.StatusConflict, certificateQuestion{"check the certificate", fingerprint})
			return
		}
	}
	if err := testNAS(r.Context(), client); err != nil {
		s.Log.Warn("connecting to "+client.System()+" failed", "error", err)
		s.reply(w, http.StatusBadGateway, failure{explain(err)})
		return
	}
	// An address that is connected already can lead to another server by now.
	known, err := s.connectedNAS(func(server store.NASServer) bool { return server.Connection.Identity() == connection.Identity() })
	switch {
	case err != nil:
		s.internalError(w, err)
	case replaces != nil:
		s.moveNAS(w, *replaces, store.KindNAS, connection, client)
	case known != nil:
		s.moveNAS(w, known.ID, store.KindNAS, connection, client)
	default:
		s.addNAS(w, store.KindNAS, connection, client)
	}
}

// moveNAS changes how a connected server is reached, for example after it got
// another address or was installed again. Its names and its history stay.
func (s *Server) moveNAS(w http.ResponseWriter, id int, kind store.NASKind, connection store.NASConnection, client nas.Client) {
	server, err := s.connectedNAS(func(server store.NASServer) bool { return server.ID == id && server.Kind == kind })
	if err != nil {
		s.internalError(w, err)
		return
	}
	if server == nil {
		s.reply(w, http.StatusNotFound, failure{monitor.ErrUnknownNAS.Error()})
		return
	}
	other, err := s.connectedNAS(func(server store.NASServer) bool {
		return server.ID != id && server.Connection.Identity() == connection.Identity()
	})
	if err != nil {
		s.internalError(w, err)
		return
	}
	if other != nil {
		s.reply(w, http.StatusConflict, failure{"This is " + s.nasName(*other) + ", which is already connected."})
		return
	}
	if !keepsIdentity(server.Connection, connection) {
		if err := s.Control.DisableNAS(id); err != nil {
			s.internalError(w, err)
			return
		}
	}
	if err := s.Store.MoveNAS(id, connection); err != nil {
		s.internalError(w, err)
		return
	}
	s.watchNAS(w, monitor.NASDevice{ID: id, Kind: kind, Client: client})
}

// keepsIdentity tells whether a server has proved to be the one from before.
// Another one must not get the key for control.
func keepsIdentity(before, now store.NASConnection) bool {
	addressBefore, fingerprintBefore := before.API()
	address, fingerprint := now.API()
	if addressBefore == "" || address == "" {
		return before.Identity() == now.Identity()
	}
	if fingerprintBefore != fingerprint || (before.TrueNAS == nil) != (now.TrueNAS == nil) {
		return false
	}
	// Without a fingerprint, the certificate only proves who has the address.
	return fingerprint != "" || addressBefore == address
}

func (s *Server) addNAS(w http.ResponseWriter, kind store.NASKind, connection store.NASConnection, client nas.Client) {
	id, err := s.Store.ConnectNAS(kind, connection)
	if err != nil {
		s.internalError(w, err)
		return
	}
	s.watchNAS(w, monitor.NASDevice{ID: id, Kind: kind, Client: client})
}

// watchNAS follows a server that was just saved, and replies with its number.
func (s *Server) watchNAS(w http.ResponseWriter, device monitor.NASDevice) {
	s.Monitor.ConnectNAS(device)
	if err := s.LoadControl(); err != nil {
		s.internalError(w, err)
		return
	}
	s.reply(w, http.StatusOK, struct {
		ID int `json:"id"`
	}{device.ID})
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

func explainBackupServer(err error) string {
	switch {
	case errors.Is(err, nas.ErrIdentity):
		return "The certificate does not match. Run the commands again on the right server."
	case errors.Is(err, nas.ErrUnauthorized):
		return "Proxmox Backup Server does not accept this token. Check the token ID and the secret."
	case errors.Is(err, nas.ErrReport):
		return "The token works, but it may not read everything. The user and the token both need the role Audit on the path /."
	default:
		return "Proxmox Backup Server does not answer at this address. Check the address, the port and the firewall."
	}
}

// nasBackups lists what is on a server that keeps backups.
func (s *Server) nasBackups(w http.ResponseWriter, r *http.Request, id int) {
	ctx, cancel := context.WithTimeout(r.Context(), backupsTimeout)
	defer cancel()
	list, err := s.Monitor.NASBackups(ctx, id)
	switch {
	case errors.Is(err, monitor.ErrNoBackups):
		s.reply(w, http.StatusNotFound, failure{err.Error()})
	case err != nil:
		s.Log.Error("reading the list of backups", "error", err)
		s.reply(w, http.StatusBadGateway, failure{"The server does not send the list of its backups at the moment"})
	default:
		s.reply(w, http.StatusOK, list)
	}
}

// withNAS finds the NAS or the Docker server that the address names.
func (s *Server) withNAS(next func(w http.ResponseWriter, r *http.Request, id int)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.Atoi(r.PathValue("server"))
		if err != nil || s.Monitor.NAS(id) == nil {
			s.reply(w, http.StatusNotFound, failure{monitor.ErrUnknownNAS.Error()})
			return
		}
		next(w, r, id)
	}
}

func (s *Server) disconnectNAS(w http.ResponseWriter, _ *http.Request, id int) {
	if err := errors.Join(s.Store.DisconnectNAS(id), s.forgetKey(), s.LoadControl()); err != nil {
		s.internalError(w, err)
		return
	}
	s.Monitor.DisconnectNAS(id)
	if err := s.Logbook.Forget(id); err != nil {
		s.internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) nasControl(w http.ResponseWriter, _ *http.Request, id int) {
	s.controlInfo(w, func() (control.Info, error) { return s.Control.NAS(id) })
}

// enableNASControl needs a code only for TrueNAS.
func (s *Server) enableNASControl(w http.ResponseWriter, r *http.Request, id int) {
	var form struct{ Code string }
	if !s.readForm(w, r, &form) {
		return
	}
	s.enableControl(w, r, func(ctx context.Context) error { return s.Control.EnableNAS(ctx, id, form.Code) })
}

func (s *Server) disableNASControl(w http.ResponseWriter, _ *http.Request, id int) {
	s.changeControl(w, s.Control.DisableNAS(id))
}

func (s *Server) powerNAS(w http.ResponseWriter, r *http.Request, id int) {
	var order nas.Order
	if !s.readForm(w, r, &order) {
		return
	}
	// Leaving the page must not end the order halfway.
	if err := s.Control.PowerNAS(context.WithoutCancel(r.Context()), id, order, s.clientAddress(r)); err != nil {
		s.refuseControl(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// nasLog returns the newest lines of the system log, or those before a time.
func (s *Server) nasLog(w http.ResponseWriter, r *http.Request, id int) {
	lines, err := s.Logbook.Lines(id, logQuery(r))
	s.recorded(w, lines, err)
}

// nasAppLog returns the newest lines of an app, or those before a time.
func (s *Server) nasAppLog(w http.ResponseWriter, r *http.Request, id int) {
	ctx, cancel := context.WithTimeout(r.Context(), nasTestTimeout)
	defer cancel()
	lines, err := s.Monitor.NASAppLog(ctx, id, r.PathValue("app"))
	var refused nas.RefusedError
	switch {
	case errors.As(err, &refused):
		s.reply(w, http.StatusBadGateway, failure{refused.Reason})
	case err != nil:
		s.Log.Error("reading the log of an app", "error", err)
		s.reply(w, http.StatusBadGateway, failure{"The server does not send the log at the moment"})
	default:
		s.reply(w, http.StatusOK, choose(lines, logQuery(r)))
	}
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

// nasStops lists when a NAS went down, and why if the log tells.
func (s *Server) nasStops(w http.ResponseWriter, _ *http.Request, id int) {
	stops, err := s.Logbook.Stops(id)
	s.recorded(w, stops, err)
}
