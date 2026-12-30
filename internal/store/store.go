// Package store keeps settings, connections, the login, custom icons and the
// history in an SQLite database.
package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

const setupCodeSetting = "setup-code"

// migrations run in order. The database remembers how many it has seen.
var migrations = []string{
	`CREATE TABLE account (
		id INTEGER PRIMARY KEY CHECK (id = 1),
		password_hash TEXT NOT NULL,
		created_at INTEGER NOT NULL
	) STRICT;
	CREATE TABLE sessions (
		token_hash BLOB PRIMARY KEY,
		created_at INTEGER NOT NULL,
		expires_at INTEGER NOT NULL
	) STRICT, WITHOUT ROWID;
	CREATE TABLE settings (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL
	) STRICT, WITHOUT ROWID;
	CREATE TABLE guest_profiles (
		guest_id INTEGER PRIMARY KEY,
		profile TEXT NOT NULL
	) STRICT;
	CREATE TABLE icons (
		id TEXT PRIMARY KEY,
		media_type TEXT NOT NULL,
		content BLOB NOT NULL,
		created_at INTEGER NOT NULL
	) STRICT;`,
	`ALTER TABLE account ADD COLUMN totp_secret TEXT NOT NULL DEFAULT '';
	ALTER TABLE account ADD COLUMN totp_step INTEGER NOT NULL DEFAULT 0;
	CREATE TABLE recovery_codes (
		code_hash BLOB PRIMARY KEY
	) STRICT, WITHOUT ROWID;`,
	// Several Proxmox servers. The one that was connected before gets the number 1.
	`CREATE TABLE proxmox_servers (
		id INTEGER PRIMARY KEY,
		identity TEXT NOT NULL DEFAULT '',
		connection TEXT,
		members TEXT NOT NULL DEFAULT '[]',
		power_token TEXT,
		console_token TEXT
	) STRICT;
	INSERT INTO proxmox_servers (id, connection, power_token, console_token)
		SELECT 1,
			(SELECT value FROM settings WHERE key = 'proxmox'),
			(SELECT value FROM settings WHERE key = 'proxmox-control'),
			(SELECT value FROM settings WHERE key = 'proxmox-console')
		WHERE EXISTS (SELECT 1 FROM settings WHERE key = 'proxmox') OR EXISTS (SELECT 1 FROM guest_profiles);
	DELETE FROM settings WHERE key IN ('proxmox', 'proxmox-control', 'proxmox-console');
	ALTER TABLE guest_profiles RENAME TO old_profiles;
	CREATE TABLE guest_profiles (
		server_id INTEGER NOT NULL,
		guest_id INTEGER NOT NULL,
		profile TEXT NOT NULL,
		PRIMARY KEY (server_id, guest_id)
	) STRICT, WITHOUT ROWID;
	INSERT INTO guest_profiles SELECT 1, guest_id, profile FROM old_profiles;
	DROP TABLE old_profiles;
	UPDATE settings SET value = json_set(value, '$.servers', json_object('1', value ->> 'server'))
		WHERE key = 'signs' AND value ->> 'server' <> '';`,
	`CREATE TABLE history_series (
		id INTEGER PRIMARY KEY,
		name TEXT NOT NULL UNIQUE
	) STRICT;
	CREATE TABLE history (
		series INTEGER NOT NULL,
		step INTEGER NOT NULL,
		time INTEGER NOT NULL,
		value REAL NOT NULL,
		PRIMARY KEY (series, step, time)
	) STRICT, WITHOUT ROWID;
	CREATE TABLE moments (
		time INTEGER PRIMARY KEY,
		base INTEGER NOT NULL,
		rank INTEGER NOT NULL,
		content BLOB NOT NULL
	) STRICT;
	CREATE TABLE alerts (
		id INTEGER PRIMARY KEY,
		key TEXT NOT NULL,
		source TEXT NOT NULL,
		device TEXT NOT NULL,
		level TEXT NOT NULL,
		title TEXT NOT NULL,
		page TEXT NOT NULL,
		started_at INTEGER NOT NULL,
		ended_at INTEGER,
		told TEXT NOT NULL
	) STRICT;
	CREATE INDEX alerts_by_end ON alerts (ended_at);`,
	// Times of lines are in microseconds, the others in seconds.
	`CREATE TABLE nas_log (
		time INTEGER NOT NULL,
		source TEXT NOT NULL,
		text TEXT NOT NULL,
		level INTEGER NOT NULL,
		kept INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY (time, source, text)
	) STRICT, WITHOUT ROWID;
	CREATE TABLE nas_stops (
		id INTEGER PRIMARY KEY,
		stopped_at INTEGER NOT NULL,
		back_at INTEGER NOT NULL,
		clean INTEGER NOT NULL
	) STRICT;`,
	`CREATE TABLE packets (
		time INTEGER PRIMARY KEY,
		until INTEGER NOT NULL,
		count INTEGER NOT NULL,
		blocked INTEGER NOT NULL,
		incoming INTEGER NOT NULL,
		device TEXT NOT NULL,
		protocol TEXT NOT NULL,
		source TEXT NOT NULL,
		source_port INTEGER NOT NULL,
		target TEXT NOT NULL,
		target_port INTEGER NOT NULL,
		rule TEXT NOT NULL
	) STRICT;
	CREATE TABLE firewall_log (
		time INTEGER PRIMARY KEY,
		topic TEXT NOT NULL,
		source TEXT NOT NULL,
		text TEXT NOT NULL,
		level INTEGER NOT NULL
	) STRICT;`,
	`CREATE TABLE power_cuts (
		started_at INTEGER PRIMARY KEY,
		ended_at INTEGER,
		off INTEGER NOT NULL
	) STRICT;
	UPDATE firewall_log SET topic = 'power' WHERE source IN ('upsmon', 'upsd', 'usbhid-ups');`,
	`CREATE TABLE nas_profiles (
		kind TEXT NOT NULL,
		name TEXT NOT NULL,
		profile TEXT NOT NULL,
		PRIMARY KEY (kind, name)
	) STRICT, WITHOUT ROWID;`,
	// Sessions from before have no key, so everybody signs in once more.
	`DELETE FROM sessions;
	ALTER TABLE sessions ADD COLUMN key_hash BLOB NOT NULL DEFAULT x'';`,
	// The NAS has the number 0 among the servers with containers.
	`CREATE TABLE docker_servers (
		id INTEGER PRIMARY KEY,
		identity TEXT NOT NULL UNIQUE,
		connection TEXT,
		control_key TEXT NOT NULL DEFAULT '',
		control INTEGER NOT NULL DEFAULT 0
	) STRICT;
	ALTER TABLE nas_profiles RENAME TO old_nas_profiles;
	CREATE TABLE nas_profiles (
		server_id INTEGER NOT NULL,
		kind TEXT NOT NULL,
		name TEXT NOT NULL,
		profile TEXT NOT NULL,
		PRIMARY KEY (server_id, kind, name)
	) STRICT, WITHOUT ROWID;
	INSERT INTO nas_profiles SELECT 0, kind, name, profile FROM old_nas_profiles;
	DROP TABLE old_nas_profiles;`,
	// Several NAS, together with the Docker servers. The one that was connected before keeps the number 0.
	`CREATE TABLE nas_servers (
		id INTEGER PRIMARY KEY,
		kind TEXT NOT NULL,
		identity TEXT NOT NULL,
		connection TEXT,
		control TEXT NOT NULL DEFAULT '{}',
		UNIQUE (kind, identity)
	) STRICT;
	INSERT INTO nas_servers SELECT id, 'docker', identity,
			CASE WHEN connection IS NOT NULL THEN json_object('program', json(connection)) END,
			CASE WHEN control_key = '' THEN '{}' ELSE json_object('allowed', json(iif(control, 'true', 'false')), 'key', control_key) END
		FROM docker_servers;
	DROP TABLE docker_servers;
	INSERT INTO nas_servers SELECT 0, 'nas', value ->> 'url', json_object('trueNAS', json(value)),
			coalesce((SELECT json_object('allowed', json('true'), 'trueNAS', json(value)) FROM settings WHERE key = 'truenas-control'), '{}')
		FROM settings WHERE key = 'truenas';
	INSERT OR IGNORE INTO nas_servers SELECT 0, 'nas', value ->> 'hostKey', json_object('program', json(value)),
			coalesce((SELECT json_object(
				'allowed', json(iif(EXISTS (SELECT 1 FROM settings WHERE key = 'openmediavault-control' AND value = 'true'), 'true', 'false')),
				'key', value ->> '$'
			) FROM settings WHERE key = 'openmediavault-control-key'), '{}')
		FROM settings WHERE key = 'openmediavault';
	DELETE FROM settings WHERE key IN ('openmediavault', 'openmediavault-control', 'openmediavault-control-key', 'truenas', 'truenas-control');
	UPDATE settings SET key = 'nas-key' WHERE key = 'openmediavault-key';
	UPDATE settings SET key = 'nas-boot/0' WHERE key = 'nas-boot';
	UPDATE settings SET value = json_remove(json_set(value, '$.nas', json_patch(
			coalesce(value -> 'dockers', '{}'),
			iif(coalesce(value ->> 'nas', '') = '', '{}', json_object('0', value ->> 'nas'))
		)), '$.dockers') WHERE key = 'signs';
	ALTER TABLE nas_log RENAME TO old_nas_log;
	CREATE TABLE nas_log (
		server_id INTEGER NOT NULL,
		time INTEGER NOT NULL,
		source TEXT NOT NULL,
		text TEXT NOT NULL,
		level INTEGER NOT NULL,
		kept INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY (server_id, time, source, text)
	) STRICT, WITHOUT ROWID;
	INSERT INTO nas_log SELECT 0, time, source, text, level, kept FROM old_nas_log;
	DROP TABLE old_nas_log;
	ALTER TABLE nas_stops ADD COLUMN server_id INTEGER NOT NULL DEFAULT 0;`,
	// A second password that can only look.
	`ALTER TABLE account ADD COLUMN view_password_hash TEXT NOT NULL DEFAULT '';
	ALTER TABLE sessions ADD COLUMN view_only INTEGER NOT NULL DEFAULT 0;`,
	`ALTER TABLE proxmox_servers ADD COLUMN backup_key TEXT;`,
}

var ErrAccountExists = errors.New("the account already exists")

type Store struct {
	db *sql.DB
}

// Path is where the database is inside of the data directory.
func Path(directory string) string {
	return filepath.Join(directory, "magirack.db")
}

func Open(directory string) (*Store, error) {
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return nil, err
	}
	path := Path(directory)
	// SQLite would let everyone read a new file, and it holds the keys to the devices.
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := file.Close(); err != nil {
		return nil, err
	}
	options := url.Values{"_pragma": {"busy_timeout(5000)", "journal_mode(WAL)", "synchronous(NORMAL)"}}
	db, err := sql.Open("sqlite", "file:"+path+"?"+options.Encode())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	store := &Store{db: db}
	if err := store.migrate(); err != nil {
		db.Close()
		return nil, fmt.Errorf("preparing the database: %w", err)
	}
	return store, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) migrate() error {
	var version int
	if err := s.db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	for ; version < len(migrations); version++ {
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if _, err := tx.Exec(migrations[version]); err != nil {
			return err
		}
		if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", version+1)); err != nil {
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// PasswordHash returns an empty string before the account is created.
func (s *Store) PasswordHash() (string, error) {
	var hash string
	err := s.db.QueryRow("SELECT password_hash FROM account").Scan(&hash)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return hash, err
}

func (s *Store) CreateAccount(passwordHash string) error {
	result, err := s.db.Exec("INSERT OR IGNORE INTO account (id, password_hash, created_at) VALUES (1, ?, ?)", passwordHash, time.Now().Unix())
	if err != nil {
		return err
	}
	if created, err := result.RowsAffected(); err != nil || created == 1 {
		return err
	}
	return ErrAccountExists
}

func (s *Store) ChangePassword(passwordHash string) error {
	_, err := s.db.Exec("UPDATE account SET password_hash = ?", passwordHash)
	return err
}

// ViewPasswordHash returns an empty string while there is no view-only login.
func (s *Store) ViewPasswordHash() (string, error) {
	var hash string
	err := s.db.QueryRow("SELECT view_password_hash FROM account").Scan(&hash)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return hash, err
}

// SaveViewPassword replaces the password of the view-only login, or removes it
// when the hash is empty. Everybody who signed in with the old one is signed out.
func (s *Store) SaveViewPassword(hash string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec("UPDATE account SET view_password_hash = ?", hash); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM sessions WHERE view_only"); err != nil {
		return err
	}
	return tx.Commit()
}

// SetupCode returns the saved code, or saves the suggested one when there is none.
func (s *Store) SetupCode(suggested string) (string, error) {
	encoded, err := json.Marshal(suggested)
	if err != nil {
		return "", err
	}
	if _, err := s.db.Exec("INSERT OR IGNORE INTO settings VALUES (?, ?)", setupCodeSetting, string(encoded)); err != nil {
		return "", err
	}
	var code string
	_, err = s.Setting(setupCodeSetting, &code)
	return code, err
}

func (s *Store) DeleteSetupCode() error {
	return s.DeleteSetting(setupCodeSetting)
}

// DeleteAccount also ends every session and two-factor login.
func (s *Store) DeleteAccount() error {
	_, err := s.db.Exec("DELETE FROM sessions; DELETE FROM recovery_codes; DELETE FROM account;")
	return err
}

// TOTPSecret returns an empty string while two-factor login is off.
func (s *Store) TOTPSecret() (string, error) {
	var secret string
	err := s.db.QueryRow("SELECT totp_secret FROM account").Scan(&secret)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return secret, err
}

// EnableTwoFactor saves the secret together with the step of the code that proved it.
func (s *Store) EnableTwoFactor(secret string, step int64, recoveryHashes [][]byte) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec("UPDATE account SET totp_secret = ?, totp_step = ?", secret, step); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM recovery_codes"); err != nil {
		return err
	}
	for _, hash := range recoveryHashes {
		if _, err := tx.Exec("INSERT INTO recovery_codes VALUES (?)", hash); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) DisableTwoFactor() error {
	_, err := s.db.Exec("UPDATE account SET totp_secret = '', totp_step = 0; DELETE FROM recovery_codes;")
	return err
}

// UseTOTPStep returns false when a code of this step or a later one was used before.
func (s *Store) UseTOTPStep(step int64) (bool, error) {
	return s.changesOne("UPDATE account SET totp_step = ? WHERE totp_step < ?", step, step)
}

// UseRecoveryCode returns false when the code is unknown or was used before.
func (s *Store) UseRecoveryCode(hash []byte) (bool, error) {
	return s.changesOne("DELETE FROM recovery_codes WHERE code_hash = ?", hash)
}

func (s *Store) changesOne(query string, values ...any) (bool, error) {
	result, err := s.db.Exec(query, values...)
	if err != nil {
		return false, err
	}
	changed, err := result.RowsAffected()
	return changed == 1, err
}

func (s *Store) RecoveryCodes() (int, error) {
	var count int
	err := s.db.QueryRow("SELECT COUNT(*) FROM recovery_codes").Scan(&count)
	return count, err
}

// Session is a browser that is signed in.
type Session struct {
	ViewOnly bool
}

func (s *Store) CreateSession(tokenHash, keyHash []byte, viewOnly bool, expires time.Time) error {
	now := time.Now().Unix()
	if _, err := s.db.Exec("DELETE FROM sessions WHERE expires_at <= ?", now); err != nil {
		return err
	}
	_, err := s.db.Exec("INSERT INTO sessions (token_hash, key_hash, view_only, created_at, expires_at) VALUES (?, ?, ?, ?, ?)", tokenHash, keyHash, viewOnly, now, expires.Unix())
	return err
}

// Session returns nil when there is no such session.
func (s *Store) Session(tokenHash, keyHash []byte) (*Session, error) {
	return s.session("token_hash = ? AND key_hash = ?", tokenHash, keyHash)
}

// SessionKnown leaves out the key.
func (s *Store) SessionKnown(tokenHash []byte) (bool, error) {
	session, err := s.session("token_hash = ?", tokenHash)
	return session != nil, err
}

func (s *Store) session(condition string, values ...any) (*Session, error) {
	var session Session
	err := s.db.QueryRow("SELECT view_only FROM sessions WHERE "+condition+" AND expires_at > ?", append(values, time.Now().Unix())...).Scan(&session.ViewOnly)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &session, nil
}

func (s *Store) DeleteSession(tokenHash []byte) error {
	_, err := s.db.Exec("DELETE FROM sessions WHERE token_hash = ?", tokenHash)
	return err
}

// DeleteOtherSessions keeps only the given session.
func (s *Store) DeleteOtherSessions(tokenHash []byte) error {
	_, err := s.db.Exec("DELETE FROM sessions WHERE token_hash <> ?", tokenHash)
	return err
}
