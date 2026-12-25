package store

import "encoding/json"

// GuestKey names a guest. IDs of guests are only unique within one Proxmox
// server or cluster.
type GuestKey struct {
	Server, Guest int
}

// NASItem names a container or a virtual machine of the NAS or of a Docker
// server. Docker gives a container a new ID with every update, but its name stays.
type NASItem struct {
	// Server is the number of the Docker server, or zero for the NAS.
	Server int    `json:"server"`
	Kind   string `json:"kind"`
	Name   string `json:"name"`
}

// Profile is what the owner added to a guest, or to a container or machine of the NAS.
type Profile struct {
	// Name replaces the usual name when it is not empty.
	Name string `json:"name"`
	// Icon replaces the usual icon when it is not empty. Guests have none.
	Icon string `json:"icon,omitempty"`
	Apps []App  `json:"apps"`
}

func (p Profile) empty() bool {
	return p.Name == "" && p.Icon == "" && len(p.Apps) == 0
}

// App is a link to something that runs inside a guest or a container.
type App struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	// Icon is the ID of an icon, or empty.
	Icon string `json:"icon"`
}

func (s *Store) Profiles() (map[GuestKey]Profile, error) {
	rows, err := s.db.Query("SELECT server_id, guest_id, profile FROM guest_profiles")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	profiles := map[GuestKey]Profile{}
	for rows.Next() {
		var key GuestKey
		var encoded string
		if err := rows.Scan(&key.Server, &key.Guest, &encoded); err != nil {
			return nil, err
		}
		var profile Profile
		if err := json.Unmarshal([]byte(encoded), &profile); err != nil {
			return nil, err
		}
		profiles[key] = profile
	}
	return profiles, rows.Err()
}

// SaveProfile removes the entry when nothing is customized.
func (s *Store) SaveProfile(key GuestKey, profile Profile) error {
	if profile.empty() {
		_, err := s.db.Exec("DELETE FROM guest_profiles WHERE server_id = ? AND guest_id = ?", key.Server, key.Guest)
		return err
	}
	encoded, err := json.Marshal(profile)
	if err != nil {
		return err
	}
	_, err = s.db.Exec("INSERT OR REPLACE INTO guest_profiles VALUES (?, ?, ?)", key.Server, key.Guest, string(encoded))
	return err
}

func (s *Store) NASProfiles() (map[NASItem]Profile, error) {
	rows, err := s.db.Query("SELECT server_id, kind, name, profile FROM nas_profiles")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	profiles := map[NASItem]Profile{}
	for rows.Next() {
		var item NASItem
		var encoded string
		if err := rows.Scan(&item.Server, &item.Kind, &item.Name, &encoded); err != nil {
			return nil, err
		}
		var profile Profile
		if err := json.Unmarshal([]byte(encoded), &profile); err != nil {
			return nil, err
		}
		profiles[item] = profile
	}
	return profiles, rows.Err()
}

// SaveNASProfile removes the entry when nothing is customized.
func (s *Store) SaveNASProfile(item NASItem, profile Profile) error {
	if profile.empty() {
		_, err := s.db.Exec("DELETE FROM nas_profiles WHERE server_id = ? AND kind = ? AND name = ?", item.Server, item.Kind, item.Name)
		return err
	}
	encoded, err := json.Marshal(profile)
	if err != nil {
		return err
	}
	_, err = s.db.Exec("INSERT OR REPLACE INTO nas_profiles VALUES (?, ?, ?, ?)", item.Server, item.Kind, item.Name, string(encoded))
	return err
}
