package store

import (
	"encoding/json"

	"github.com/Mati-l33t/magirack/internal/linuxnas"
	"github.com/Mati-l33t/magirack/internal/pbs"
	"github.com/Mati-l33t/magirack/internal/truenas"
)

// NASKind is what a server is there for. All of them tell the same about
// themselves, but a Docker server is shown as a computer.
type NASKind string

const (
	KindNAS    NASKind = "nas"
	KindDocker NASKind = "docker"
)

// NASConnection leads to a server in one of these ways.
type NASConnection struct {
	// Program is the small program of MagiRack, which is started over SSH.
	Program *linuxnas.Connection `json:"program,omitempty"`
	// TrueNAS is read over its own API.
	TrueNAS *truenas.Connection `json:"trueNAS,omitempty"`
	// Backup is a Proxmox Backup Server, which is read over its own API too.
	Backup *pbs.Connection `json:"backup,omitempty"`
}

// API tells how a server with an API of its own is reached. The address is
// empty for the others.
func (c NASConnection) API() (address, fingerprint string) {
	switch {
	case c.TrueNAS != nil:
		return c.TrueNAS.URL, c.TrueNAS.Fingerprint
	case c.Backup != nil:
		return c.Backup.URL, c.Backup.Fingerprint
	default:
		return "", ""
	}
}

// Identity stays the same when a server is disconnected and connected again.
func (c NASConnection) Identity() string {
	if address, _ := c.API(); address != "" {
		return address
	}
	return c.Program.HostKey
}

// NASControl is what starting and stopping on a server needs.
type NASControl struct {
	// Allowed is what the owner has chosen.
	Allowed bool `json:"allowed"`
	// Key is the private SSH key for it. It exists before the owner allows
	// anything, because the setup commands contain its public half.
	Key string `json:"key,omitempty"`
	// TrueNAS is the key for the API of TrueNAS.
	TrueNAS *truenas.Key `json:"trueNAS,omitempty"`
}

// NASServer is a NAS or a Docker server.
type NASServer struct {
	// ID stays the same when the server is disconnected and connected again, so
	// it finds its names, links and history. The first NAS has the number 0.
	ID         int
	Kind       NASKind
	Connection NASConnection
	Control    NASControl
}

// NASServers lists the connected servers.
func (s *Store) NASServers() ([]NASServer, error) {
	rows, err := s.db.Query("SELECT id, kind, connection, control FROM nas_servers WHERE connection IS NOT NULL ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var servers []NASServer
	for rows.Next() {
		var server NASServer
		var connection, control string
		if err := rows.Scan(&server.ID, &server.Kind, &connection, &control); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(connection), &server.Connection); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(control), &server.Control); err != nil {
			return nil, err
		}
		servers = append(servers, server)
	}
	return servers, rows.Err()
}

// ConnectNAS saves where a server is, and returns its number.
func (s *Store) ConnectNAS(kind NASKind, connection NASConnection) (int, error) {
	encoded, err := json.Marshal(connection)
	if err != nil {
		return 0, err
	}
	var id int
	err = s.db.QueryRow(`INSERT INTO nas_servers (id, kind, identity, connection) VALUES (
			CASE WHEN ?1 = 'nas' AND NOT EXISTS (SELECT 1 FROM nas_servers WHERE id = 0) THEN 0 END, ?1, ?2, ?3
		) ON CONFLICT (kind, identity) DO UPDATE SET connection = excluded.connection RETURNING id`,
		kind, connection.Identity(), string(encoded)).Scan(&id)
	return id, err
}

// MoveNAS changes where a connected server is. It takes the place of a server
// that was there before and is disconnected.
func (s *Store) MoveNAS(id int, connection NASConnection) error {
	encoded, err := json.Marshal(connection)
	if err != nil {
		return err
	}
	_, err = s.db.Exec("UPDATE OR REPLACE nas_servers SET identity = ?, connection = ? WHERE id = ? AND connection IS NOT NULL", connection.Identity(), string(encoded), id)
	return err
}

// DisconnectNAS forgets the way to a server and its keys, and keeps the names and links.
func (s *Store) DisconnectNAS(id int) error {
	_, err := s.db.Exec("UPDATE nas_servers SET connection = NULL, control = '{}' WHERE id = ?", id)
	return err
}

// SaveNASControl changes nothing on a server that is not connected.
func (s *Store) SaveNASControl(id int, control NASControl) error {
	encoded, err := json.Marshal(control)
	if err != nil {
		return err
	}
	_, err = s.db.Exec("UPDATE nas_servers SET control = ? WHERE id = ? AND connection IS NOT NULL", string(encoded), id)
	return err
}
