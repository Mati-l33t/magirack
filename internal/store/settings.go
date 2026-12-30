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
	// NAS holds the names of the NAS and Docker servers by their number.
	NAS      map[int]string `json:"nas"`
	Firewall string         `json:"firewall"`
	Switch   string         `json:"switch"`
	UPS      string         `json:"ups"`
	// Racks holds the number of the rack for the devices that are not in the
	// first one. Its keys are the names from the browser, as in "docker/3".
	Racks map[string]int `json:"racks"`
}

func (s *Store) Signs() (Signs, error) {
	var signs Signs
	_, err := s.Setting(signsSetting, &signs)
	return signs, err
}

func (s *Store) SaveSigns(signs Signs) error {
	return s.SaveSetting(signsSetting, signs)
}

const brandSetting = "brand"

// WebsitesSetting is where the websites to watch are.
const WebsitesSetting = "websites"

// Brand is what the owner wants to see at the top of the page instead of the
// name and logo of MagiRack. Empty parts leave the choice to the browser.
type Brand struct {
	Name string `json:"name"`
	// Logo is the ID of an icon.
	Logo string `json:"logo"`
}

func (s *Store) Brand() (Brand, error) {
	var brand Brand
	_, err := s.Setting(brandSetting, &brand)
	return brand, err
}

func (s *Store) SaveBrand(brand Brand) error {
	return s.SaveSetting(brandSetting, brand)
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
		UNION SELECT value ->> 'logo' FROM settings WHERE key = ? AND value ->> 'logo' IS NOT NULL
		UNION SELECT icon.value FROM settings, json_each(settings.value, '$.sites') AS site, json_each(site.value) AS icon
			WHERE settings.key = ? AND icon.key IN ('icon', 'siteIcon') AND icon.value IS NOT NULL
	)`, time.Now().Add(-olderThan).Unix(), brandSetting, WebsitesSetting)
	return err
}
