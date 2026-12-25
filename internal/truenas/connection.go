// Package truenas reads the state of a TrueNAS server over its API, with the key
// of a user that may only read.
package truenas

import (
	"encoding/base64"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"strings"

	"github.com/Mati-l33t/magirack/internal/certificate"
)

const defaultPort = "443"

var (
	ErrCode    = errors.New("this is not a complete connection code")
	ErrAddress = errors.New("the address has to look like 192.0.2.20 or https://truenas.example")
	ErrKey     = errors.New("enter the user name and the complete API key")
	// ErrOld means that the server has no API of the kind that this package needs.
	ErrOld = errors.New("this version of TrueNAS is too old")
)

// Connection is everything needed to reach a TrueNAS server.
type Connection struct {
	// URL always starts with https. TrueNAS revokes a key that arrives without encryption.
	URL  string `json:"url"`
	User string `json:"user"`
	Key  string `json:"key"`
	// Fingerprint is the SHA-256 fingerprint of the server certificate. When
	// empty, the certificate has to be signed by an authority the system trusts.
	Fingerprint string `json:"fingerprint"`
}

func (c Connection) validate() error {
	if c.User == "" || c.Key == "" || strings.ContainsAny(c.User+c.Key, " \t\r\n") {
		return ErrKey
	}
	address, err := ParseAddress(c.URL)
	if err != nil || address != c.URL {
		return ErrAddress
	}
	return nil
}

// ParseAddress completes an address typed by hand with the scheme and port.
func ParseAddress(text string) (string, error) {
	text = strings.TrimSpace(text)
	if address, err := netip.ParseAddr(text); err == nil {
		return "https://" + net.JoinHostPort(address.String(), defaultPort), nil
	}
	if !strings.Contains(text, "://") {
		text = "https://" + text
	}
	address, err := url.Parse(text)
	if err != nil || address.Scheme != "https" || address.Hostname() == "" || address.User != nil {
		return "", ErrAddress
	}
	port := address.Port()
	if port == "" {
		port = defaultPort
	}
	return "https://" + net.JoinHostPort(address.Hostname(), port), nil
}

// ParseCode reads the connection code printed by the setup commands: the
// address, the certificate fingerprint and the new key in one line.
func ParseCode(code string) (Connection, error) {
	decoded, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(code), ""))
	if err != nil {
		return Connection{}, ErrCode
	}
	parts := strings.SplitN(string(decoded), "|", 3)
	if len(parts) != 3 {
		return Connection{}, ErrCode
	}
	address, err := ParseAddress(parts[0])
	if err != nil {
		return Connection{}, ErrCode
	}
	// OpenSSL prints "sha256 Fingerprint=AB:CD".
	_, fingerprint, found := strings.Cut(parts[1], "=")
	if _, err := certificate.Decode(fingerprint); !found || err != nil {
		return Connection{}, ErrCode
	}
	key, err := parseKey([]byte(parts[2]))
	if err != nil {
		return Connection{}, err
	}
	connection := Connection{URL: address, User: key.User, Key: key.Key, Fingerprint: strings.TrimSpace(fingerprint)}
	if connection.validate() != nil {
		return Connection{}, ErrCode
	}
	return connection, nil
}
