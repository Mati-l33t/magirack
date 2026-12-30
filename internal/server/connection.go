package server

import (
	"context"
	"errors"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Mati-l33t/magirack/internal/certificate"
	"github.com/Mati-l33t/magirack/internal/monitor"
	"github.com/Mati-l33t/magirack/internal/proxmox"
	"github.com/Mati-l33t/magirack/internal/store"
)

const testTimeout = 15 * time.Second

var errConnected = errors.New("this server is already connected, by itself or as part of its cluster")

// connectionInfo never contains the secret.
type connectionInfo struct {
	ID          int    `json:"id"`
	URL         string `json:"url"`
	TokenID     string `json:"tokenId"`
	Fingerprint string `json:"fingerprint"`
	monitor.Status
}

// connections lists the Proxmox servers and clusters.
func (s *Server) connections(w http.ResponseWriter, _ *http.Request) {
	servers, err := s.Store.ProxmoxServers()
	if err != nil {
		s.internalError(w, err)
		return
	}
	list := []connectionInfo{}
	for _, server := range servers {
		watched := s.Monitor.Server(server.ID)
		if server.Connection == nil || watched == nil {
			continue
		}
		list = append(list, connectionInfo{
			ID:          server.ID,
			URL:         server.Connection.URL,
			TokenID:     server.Connection.TokenID,
			Fingerprint: server.Connection.Fingerprint,
			Status:      watched.Status(),
		})
	}
	s.reply(w, http.StatusOK, list)
}

// withServer passes on the number of the connection from the address.
func (s *Server) withServer(next func(w http.ResponseWriter, r *http.Request, server int)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.Atoi(r.PathValue("server"))
		if err != nil || s.Monitor.Server(id) == nil {
			s.reply(w, http.StatusNotFound, failure{"this server is not connected"})
			return
		}
		next(w, r, id)
	}
}

type connectionForm struct {
	// Code comes from the setup commands and contains everything.
	Code string

	Address string
	TokenID string
	Secret  string
	// Fingerprint is the certificate that the owner has checked.
	Fingerprint string
}

// certificateQuestion asks the owner to compare a certificate that no known
// authority has signed.
type certificateQuestion struct {
	Error       string `json:"error"`
	Fingerprint string `json:"fingerprint"`
}

// add connects another server or cluster.
func (s *Server) add(w http.ResponseWriter, r *http.Request) {
	s.connect(w, r, 0)
}

// connect tests a connection before saving it. The ID is zero for a new one.
func (s *Server) connect(w http.ResponseWriter, r *http.Request, id int) {
	var form connectionForm
	if !s.readForm(w, r, &form) {
		return
	}
	connection, err := form.connection()
	if err != nil {
		s.reply(w, http.StatusBadRequest, failure{err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), testTimeout)
	defer cancel()

	if connection.Fingerprint == "" {
		fingerprint, trusted, err := certificate.Probe(ctx, connection.URL)
		if err != nil {
			s.reply(w, http.StatusBadGateway, failure{explain(err)})
			return
		}
		if !trusted {
			s.reply(w, http.StatusConflict, certificateQuestion{"check the certificate", fingerprint})
			return
		}
	}
	client, err := proxmox.New(connection)
	if err != nil {
		s.reply(w, http.StatusBadRequest, failure{err.Error()})
		return
	}
	found, err := inspect(ctx, client)
	if err != nil {
		s.Log.Warn("connecting to Proxmox failed", "error", err)
		s.reply(w, http.StatusBadGateway, failure{explain(err)})
		return
	}
	found.server.Connection = &connection
	if err := s.save(id, found); err != nil {
		if errors.Is(err, errConnected) {
			s.reply(w, http.StatusBadRequest, failure{err.Error()})
			return
		}
		s.internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// inspected is what a connection leads to.
type inspected struct {
	server store.ProxmoxServer
	// local is the name of the server that answered.
	local string
}

// inspect finds out whether the token works and what it can see.
func inspect(ctx context.Context, client *proxmox.Client) (inspected, error) {
	cluster, err := client.Cluster(ctx)
	if err != nil {
		return inspected{}, err
	}
	var found inspected
	for _, node := range cluster.Nodes {
		if node.Local {
			found.local = node.Name
		}
	}
	if _, err := client.NodeStatus(ctx, found.local); err != nil {
		return inspected{}, err
	}
	// Without an answer, the monitor asks for the certificates again later.
	identity, fingerprint, _ := client.Identify(ctx, found.local)
	found.server.Identity = identity
	for _, node := range cluster.Nodes {
		member := proxmox.Member{Name: node.Name, Address: node.Address}
		if node.Local {
			member.Fingerprint = fingerprint
		}
		found.server.Members = append(found.server.Members, member)
	}
	return found, nil
}

// save starts to watch a tested server. A new one that was connected before
// gets its number back, and with it the names and links of its guests.
func (s *Server) save(id int, found inspected) error {
	s.connecting.Lock()
	defer s.connecting.Unlock()
	servers, err := s.Store.ProxmoxServers()
	if err != nil {
		return err
	}
	server := found.server
	server.ID = id
	for _, known := range servers {
		switch {
		case known.ID == id:
			if (known.Identity == "" || known.Identity == server.Identity) && sameCertificate(known, *server.Connection) {
				// Only the key for reading is new, so the ones for control still fit.
				server.Power, server.Consoles, server.Backups = known.Power, known.Consoles, known.Backups
			}
		case known.Connection != nil:
			if sameServer(known, found) {
				return errConnected
			}
		case server.ID == 0 && (known.Identity == "" || known.Identity == server.Identity):
			server.ID = known.ID
		}
	}
	if server.ID, err = s.Store.SaveProxmoxServer(server); err != nil {
		return err
	}
	if err := s.Monitor.Connect(server); err != nil {
		return err
	}
	return s.LoadControl()
}

// sameCertificate tells whether a connection leads to a server that is known
// already. Everything else that a server tells about itself could be a lie, and
// it would get the keys for control.
func sameCertificate(known store.ProxmoxServer, connection proxmox.Connection) bool {
	if connection.Fingerprint == "" {
		return known.Connection.Fingerprint == "" && known.Connection.URL == connection.URL
	}
	return strings.EqualFold(known.Connection.Fingerprint, connection.Fingerprint) ||
		slices.ContainsFunc(known.Members, func(member proxmox.Member) bool { return strings.EqualFold(member.Fingerprint, connection.Fingerprint) })
}

// sameServer tells whether a server is connected already. The certificate alone
// is not enough, because a copied installation has the same one.
func sameServer(known store.ProxmoxServer, found inspected) bool {
	if known.Connection.URL == found.server.Connection.URL {
		return true
	}
	return known.Identity != "" && known.Identity == found.server.Identity &&
		slices.ContainsFunc(known.Members, func(member proxmox.Member) bool { return member.Name == found.local })
}

func (f connectionForm) connection() (proxmox.Connection, error) {
	if f.Code != "" {
		return proxmox.ParseCode(f.Code)
	}
	address, err := proxmox.ParseAddress(f.Address)
	return proxmox.Connection{
		URL:         address,
		TokenID:     strings.TrimSpace(f.TokenID),
		Secret:      strings.TrimSpace(f.Secret),
		Fingerprint: f.Fingerprint,
	}, err
}

func explain(err error) string {
	var network net.Error
	switch {
	case errors.Is(err, proxmox.ErrUnauthorized):
		return "Proxmox does not accept this token. Check the token ID and the secret."
	case errors.Is(err, proxmox.ErrForbidden):
		return "The token works, but it may not read anything. Give the role PVEAuditor to both the user and the token."
	case errors.Is(err, certificate.ErrChanged):
		return "The certificate does not match. Run the commands again on the right server."
	case errors.As(err, &network), errors.Is(err, context.DeadlineExceeded):
		return "Nothing answers at this address. Check the address, the port and the firewall."
	default:
		return "This does not look like a Proxmox server."
	}
}

func (s *Server) disconnect(w http.ResponseWriter, _ *http.Request, id int) {
	s.connecting.Lock()
	defer s.connecting.Unlock()
	if err := s.Store.DisconnectProxmox(id); err != nil {
		s.internalError(w, err)
		return
	}
	s.Monitor.Disconnect(id)
	if err := s.LoadControl(); err != nil {
		s.internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
