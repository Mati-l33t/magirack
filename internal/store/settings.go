package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// Setting decodes a saved setting into value and reports whether it exists.
func (s *Store) Setting(key string, value any) (bool, error) {
	var encoded string
	err := s.db.QueryRow("SELECT value FROM settings WHERE key = ?", key).Scan(&encoded)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, json.Unmarshal([]byte(encoded), value)
}

func (s *Store) SaveSetting(key string, value any) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = s.db.Exec("INSERT OR REPLACE INTO settings VALUES (?, ?)", key, string(encoded))
	return err
}

func (s *Store) DeleteSetting(key string) error {
	_, err := s.db.Exec("DELETE FROM settings WHERE key = ?", key)
	return err
}

const signsSetting = "signs"

// Signs are the names the owner gave to the devices in the rack. Empty ones
// leave the choice to the browser.
type Signs struct {
	// Servers holds the names of Proxmox servers by their ID, as in "1.pve".
	// The number alone stands for the server that the connection leads to.
	Servers map[string]string `json:"servers"`
	// Dockers holds the names of Docker servers by their number.
	Dockers  map[int]string `json:"dockers"`
	NAS      string         `json:"nas"`
	Firewall string         `json:"firewall"`
	Switch   string         `json:"switch"`
	UPS      string         `json:"ups"`
}

func (s *Store) Signs() (Signs, error) {
	var signs Signs
	_, err := s.Setting(signsSetting, &signs)
	return signs, err
}

func (s *Store) SaveSigns(signs Signs) error {
	return s.SaveSetting(signsSetting, signs)
}

type Icon struct {
	MediaType string
	Content   []byte
}

// Icon returns nil when there is no icon with this ID.
func (s *Store) Icon(id string) (*Icon, error) {
	var icon Icon
	err := s.db.QueryRow("SELECT media_type, content FROM icons WHERE id = ?", id).Scan(&icon.MediaType, &icon.Content)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &icon, err
}

func (s *Store) SaveIcon(id string, icon Icon) error {
	_, err := s.db.Exec("INSERT OR REPLACE INTO icons VALUES (?, ?, ?, ?)", id, icon.MediaType, icon.Content, time.Now().Unix())
	return err
}

// DeleteUnusedIcons removes icons that nothing uses. Recent ones stay, because
// they may belong to a form that is not saved yet.
func (s *Store) DeleteUnusedIcons(olderThan time.Duration) error {
	_, err := s.db.Exec(`DELETE FROM icons WHERE created_at < ? AND id NOT IN (
		SELECT app.value ->> 'icon' FROM (
			SELECT profile FROM guest_profiles UNION ALL SELECT profile FROM nas_profiles
		), json_each(profile, '$.apps') AS app WHERE app.value ->> 'icon' IS NOT NULL
		UNION SELECT profile ->> 'icon' FROM nas_profiles WHERE profile ->> 'icon' IS NOT NULL
	)`, time.Now().Add(-olderThan).Unix())
	return err
}
