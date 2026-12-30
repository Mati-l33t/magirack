// Package pbs reads the state of a Proxmox Backup Server over its API, with a
// token that may only look.
package pbs

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"regexp"
	"strings"

	"github.com/Mati-l33t/magirack/internal/address"
	"github.com/Mati-l33t/magirack/internal/certificate"
)

const defaultPort = "8007"

var (
	ErrCode    = errors.New("this is not a complete connection code")
	ErrAddress = errors.New("the address has to look like 192.0.2.30 or https://pbs.example:8007")
	ErrToken   = errors.New("the token ID has to look like magirack@pbs!rack, together with its secret")
)

// Connection is everything needed to reach a Proxmox Backup Server.
type Connection struct {
	URL     string `json:"url"`
	TokenID string `json:"tokenId"`
	Secret  string `json:"secret"`
	// Fingerprint is the SHA-256 fingerprint of the server certificate. When
	// empty, the certificate has to be signed by an authority the system trusts.
	Fingerprint string `json:"fingerprint"`
}

var tokenID = regexp.MustCompile(`^[^\s:/!=]+@[A-Za-z][\w.-]+![A-Za-z0-9_][\w.-]*$`)

func (c Connection) validate() error {
	if !tokenID.MatchString(c.TokenID) || c.Secret == "" || strings.ContainsAny(c.Secret, " :\t\r\n") {
		return ErrToken
	}
	if complete, err := ParseAddress(c.URL); err != nil || complete != c.URL {
		return ErrAddress
	}
	return nil
}

// ParseAddress completes an address typed by hand with the scheme and port.
func ParseAddress(text string) (string, error) {
	complete, err := address.Complete(text, defaultPort)
	if err != nil {
		return "", ErrAddress
	}
	return complete, nil
}

// ParseCode reads the connection code printed by the setup commands: the
// address, the certificate fingerprint and the new token in one line.
func ParseCode(code string) (Connection, error) {
	decoded, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(code), ""))
	if err != nil {
		return Connection{}, ErrCode
	}
	parts := strings.SplitN(string(decoded), "|", 3)
	if len(parts) != 3 {
		return Connection{}, ErrCode
	}
	url, err := ParseAddress(parts[0])
	if err != nil {
		return Connection{}, ErrCode
	}
	fingerprint := strings.TrimSpace(parts[1])
	if _, err := certificate.Decode(fingerprint); err != nil {
		return Connection{}, ErrCode
	}
	var token struct {
		ID     string `json:"tokenid"`
		Secret string `json:"value"`
	}
	// The server prints "Result:" in front of it.
	if err := json.Unmarshal([]byte(strings.TrimPrefix(strings.TrimSpace(parts[2]), "Result:")), &token); err != nil {
		return Connection{}, ErrCode
	}
	connection := Connection{URL: url, TokenID: token.ID, Secret: token.Secret, Fingerprint: strings.ToUpper(fingerprint)}
	if connection.validate() != nil {
		return Connection{}, ErrCode
	}
	return connection, nil
}
