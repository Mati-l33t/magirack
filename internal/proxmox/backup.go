package proxmox

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const (
	backupPrivilege = "VM.Backup"
	spacePrivilege  = "Datastore.AllocateSpace"
)

var (
	// ErrNoBackups means that a token works, but may not save guests.
	ErrNoBackups = errors.New("the API token may not make backups")
	// ErrStorages means that a token may write to more than the one storage it is for.
	ErrStorages = errors.New("the API token has to be for one storage only")
	// ErrNotStarted means that Proxmox had nothing to do, for example because the guest has just moved.
	ErrNotStarted = errors.New("no backup was started")
)

// BackupKey is a token that may save guests to one storage.
type BackupKey struct {
	Token
	Storage string `json:"storage"`
}

// Saver makes backups. It uses a token of its own, so the one for reading stays
// read only.
type Saver struct {
	client  *Client
	storage string
}

// NewSaver reaches the same server as the connection for reading.
func NewSaver(connection Connection, key BackupKey) (*Saver, error) {
	connection.TokenID, connection.Secret = key.ID, key.Secret
	client, err := New(connection)
	if err != nil {
		return nil, err
	}
	return &Saver{client, key.Storage}, nil
}

// FindBackupStorage checks the permissions of a token without changing anything,
// and returns the storage it is for. A token that may write everywhere could also
// replace the disks of guests, so it is refused.
func FindBackupStorage(ctx context.Context, connection Connection, token Token) (string, error) {
	saver, err := NewSaver(connection, BackupKey{Token: token})
	if err != nil {
		return "", err
	}
	var permissions map[string]map[string]Number
	err = saver.client.get(ctx, "/access/permissions", nil, &permissions)
	if errors.Is(err, ErrForbidden) {
		return "", ErrNoBackups
	}
	if err != nil {
		return "", err
	}
	if _, allowed := permissions["/vms"][backupPrivilege]; !allowed {
		return "", ErrNoBackups
	}
	var storages []string
	for path, privileges := range permissions {
		if _, allowed := privileges[spacePrivilege]; !allowed {
			continue
		}
		if path == "/" || path == "/storage" {
			return "", ErrStorages
		}
		if name, found := strings.CutPrefix(path, "/storage/"); found {
			storages = append(storages, name)
		}
	}
	switch len(storages) {
	case 0:
		return "", ErrNoBackups
	case 1:
		return storages[0], nil
	default:
		return "", ErrStorages
	}
}

// Backup starts to save one guest and returns the ID of the task. The guest
// keeps running. Once the new backup is complete, Proxmox deletes the oldest one
// if the storage has a limit, as it does for its own jobs. Without this it would
// refuse the backup whenever that limit is reached, which is most of the time.
func (s *Saver) Backup(ctx context.Context, node string, guest int) (task string, err error) {
	err = s.client.request(ctx, http.MethodPost, nodePath(node, "/vzdump"), url.Values{
		"vmid":           {strconv.Itoa(guest)},
		"storage":        {s.storage},
		"mode":           {"snapshot"},
		"compress":       {"zstd"},
		"remove":         {"1"},
		"notes-template": {"{{guestname}}"},
	}, &task)
	switch {
	case errors.Is(err, ErrForbidden):
		return "", ErrNoBackups
	case err == nil && !strings.HasPrefix(task, "UPID:"):
		return "", ErrNotStarted
	}
	return task, err
}
