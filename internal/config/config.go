// Package config reads the configuration file.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"os"
)

const DefaultPath = "/etc/magirack/magirack.json"

// Config holds what has to be known before the app starts. Everything else is
// set in the browser.
type Config struct {
	// Listen is the address of the web server, for example ":8420".
	Listen string `json:"listen"`
	// DataDir holds the database.
	DataDir string `json:"dataDir"`
	// TrustedProxies are reverse proxies whose forwarding headers are believed.
	TrustedProxies []netip.Addr `json:"trustedProxies"`
}

// Load returns the defaults when the file does not exist.
func Load(path string) (Config, error) {
	config := Config{
		Listen:  ":8420",
		DataDir: "/var/lib/magirack",
	}
	file, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return config, nil
	}
	if err != nil {
		return config, err
	}
	defer file.Close()

	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&config); err != nil {
		return config, fmt.Errorf("%s: %w", path, err)
	}
	return config, nil
}
