package store

import (
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/Mati-l33t/magirack/internal/proxmox"
)

// ProxmoxServer is a server or a whole cluster that is reached with one key.
type ProxmoxServer struct {
	// ID stays the same when the server is disconnected and connected again, so
	// it finds its names and links.
	ID int
	// Identity tells servers apart even when their address changes. It is empty
	// until the server has been asked for it.
	Identity string
	// Connection is nil while the server is disconnected.
	Connection *proxmox.Connection
	// Members are the servers of the cluster that were seen last.
	Members []proxmox.Member
	// Power and Consoles are nil while the owner does not allow them.
	Power    *proxmox.Token
	Consoles *proxmox.Token
}

// ProxmoxServers lists all servers, including the disconnected ones.
func (s *Store) ProxmoxServers() ([]ProxmoxServer, error) {
	rows, err := s.db.Query("SELECT id, identity, connection, members, power_token, console_token FROM proxmox_servers ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var servers []ProxmoxServer
	for rows.Next() {
		var server ProxmoxServer
		var connection, power, consoles sql.NullString
		var members string
		if err := rows.Scan(&server.ID, &server.Identity, &connection, &members, &power, &consoles); err != nil {
			return nil, err
		}
		err := errors.Join(
			json.Unmarshal([]byte(members), &server.Members),
			decode(connection, &server.Connection),
			decode(power, &server.Power),
			decode(consoles, &server.Consoles),
		)
		if err != nil {
			return nil, err
		}
		servers = append(servers, server)
	}
	return servers, rows.Err()
}

func decode[T any](encoded sql.NullString, value **T) error {
	if !encoded.Valid {
		return nil
	}
	return json.Unmarshal([]byte(encoded.String), value)
}

// encode returns nothing for a nil pointer.
func encode[T any](value *T) (sql.NullString, error) {
	if value == nil {
		return sql.NullString{}, nil
	}
	encoded, err := json.Marshal(value)
	return sql.NullString{String: string(encoded), Valid: true}, err
}

// SaveProxmoxServer creates the server when its ID is zero, and returns the ID.
func (s *Store) SaveProxmoxServer(server ProxmoxServer) (int, error) {
	connection, err := encode(server.Connection)
	if err != nil {
		return 0, err
	}
	members, err := encodeMembers(server.Members)
	if err != nil {
		return 0, err
	}
	power, err := encode(server.Power)
	if err != nil {
		return 0, err
	}
	consoles, err := encode(server.Consoles)
	if err != nil {
		return 0, err
	}
	id := sql.NullInt64{Int64: int64(server.ID), Valid: server.ID != 0}
	result, err := s.db.Exec("INSERT OR REPLACE INTO proxmox_servers VALUES (?, ?, ?, ?, ?, ?)",
		id, server.Identity, connection, members, power, consoles)
	if err != nil {
		return 0, err
	}
	created, err := result.LastInsertId()
	return int(created), err
}

func encodeMembers(members []proxmox.Member) (string, error) {
	if members == nil {
		members = []proxmox.Member{}
	}
	encoded, err := json.Marshal(members)
	return string(encoded), err
}

// SaveProxmoxMembers remembers what a connected server has told about itself.
func (s *Store) SaveProxmoxMembers(id int, identity string, members []proxmox.Member) error {
	encoded, err := encodeMembers(members)
	if err != nil {
		return err
	}
	_, err = s.db.Exec("UPDATE proxmox_servers SET identity = ?, members = ? WHERE id = ? AND connection IS NOT NULL", identity, encoded, id)
	return err
}

// SaveProxmoxPower allows starting and stopping guests, or forbids it without a token.
func (s *Store) SaveProxmoxPower(id int, token *proxmox.Token) error {
	return s.saveToken("UPDATE proxmox_servers SET power_token = ? WHERE id = ?", id, token)
}

// SaveProxmoxConsoles allows opening consoles, or forbids it without a token.
func (s *Store) SaveProxmoxConsoles(id int, token *proxmox.Token) error {
	return s.saveToken("UPDATE proxmox_servers SET console_token = ? WHERE id = ?", id, token)
}

func (s *Store) saveToken(statement string, id int, token *proxmox.Token) error {
	encoded, err := encode(token)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(statement, encoded, id)
	return err
}

// DisconnectProxmox forgets every key and keeps the names and links of the guests.
func (s *Store) DisconnectProxmox(id int) error {
	_, err := s.db.Exec("UPDATE proxmox_servers SET connection = NULL, members = '[]', power_token = NULL, console_token = NULL WHERE id = ?", id)
	return err
}
