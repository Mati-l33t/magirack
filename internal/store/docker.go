package store

import (
	"database/sql"

	"github.com/Mati-l33t/magirack/internal/linuxnas"
)

// DockerServer is a server with containers that stands next to the NAS.
type DockerServer struct {
	// ID stays the same when the server is disconnected and connected again, so
	// it finds its names, links and history.
	ID         int
	Connection linuxnas.Connection
	// ControlKey is the private SSH key for starting and stopping. It exists
	// before the owner allows that, because the setup commands contain its public half.
	ControlKey string
	Control    bool
}

// DockerServers lists the connected servers.
func (s *Store) DockerServers() ([]DockerServer, error) {
	rows, err := s.db.Query("SELECT id, connection, control_key, control FROM docker_servers WHERE connection IS NOT NULL ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var servers []DockerServer
	for rows.Next() {
		var server DockerServer
		var connection sql.NullString
		if err := rows.Scan(&server.ID, &connection, &server.ControlKey, &server.Control); err != nil {
			return nil, err
		}
		saved := &server.Connection
		if err := decode(connection, &saved); err != nil {
			return nil, err
		}
		servers = append(servers, server)
	}
	return servers, rows.Err()
}

// ConnectDocker saves where a server is, and returns its number. The host key
// tells whether it was connected before.
func (s *Store) ConnectDocker(connection linuxnas.Connection) (int, error) {
	encoded, err := encode(&connection)
	if err != nil {
		return 0, err
	}
	var id int
	err = s.db.QueryRow(`INSERT INTO docker_servers (identity, connection) VALUES (?, ?)
		ON CONFLICT (identity) DO UPDATE SET connection = excluded.connection RETURNING id`, connection.HostKey, encoded).Scan(&id)
	return id, err
}

// DisconnectDocker forgets the way to a server and its key, and keeps the names and links.
func (s *Store) DisconnectDocker(id int) error {
	_, err := s.db.Exec("UPDATE docker_servers SET connection = NULL, control_key = '', control = 0 WHERE id = ?", id)
	return err
}

// SaveDockerControl changes the key for starting and stopping, and whether it may be used.
func (s *Store) SaveDockerControl(id int, key string, allowed bool) error {
	_, err := s.db.Exec("UPDATE docker_servers SET control_key = ?, control = ? WHERE id = ? AND connection IS NOT NULL", key, allowed, id)
	return err
}
