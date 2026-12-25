package proxmox

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"strings"

	"github.com/Mati-l33t/magirack/internal/certificate"
)

const (
	defaultPort = "8006"
)

var (
	ErrCode    = errors.New("this is not a complete connection code")
	ErrAddress = errors.New("the address has to look like 192.0.2.10 or https://pve.example:8006")
	ErrToken   = errors.New("the token ID has to look like magirack@pve!monitor, together with its secret")
)

// Connection is everything needed to reach a Proxmox server.
type Connection struct {
	URL     string `json:"url"`
	TokenID string `json:"tokenId"`
	Secret  string `json:"secret"`
	// Fingerprint is the SHA-256 fingerprint of the server certificate. When
	// empty, the certificate has to be signed by an authority the system trusts.
	Fingerprint string `json:"fingerprint"`
}

var tokenID = regexp.MustCompile(`^[^\s:/!=]+@[A-Za-z][\w.-]+![A-Za-z][\w.-]+$`)

func (c Connection) validate() error {
	if !tokenID.MatchString(c.TokenID) || c.Secret == "" || strings.ContainsAny(c.Secret, " \r\n") {
		return ErrToken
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
	address, err := ParseAddress(parts[0])
	if err != nil {
		return Connection{}, ErrCode
	}
	// OpenSSL prints "sha256 Fingerprint=AB:CD".
	_, fingerprint, found := strings.Cut(parts[1], "=")
	if _, err := certificate.Decode(fingerprint); !found || err != nil {
		return Connection{}, ErrCode
	}
	token, err := parseToken(parts[2])
	if err != nil {
		return Connection{}, err
	}
	connection := Connection{
		URL:         address,
		TokenID:     token.ID,
		Secret:      token.Secret,
		Fingerprint: strings.TrimSpace(fingerprint),
	}
	if connection.validate() != nil {
		return Connection{}, ErrCode
	}
	return connection, nil
}

// Token is a key for the API.
type Token struct {
	ID     string `json:"id"`
	Secret string `json:"secret"`
}

// parseToken reads the answer of "pveum user token add".
func parseToken(text string) (Token, error) {
	var token struct {
		ID     string `json:"full-tokenid"`
		Secret string `json:"value"`
	}
	if err := json.Unmarshal([]byte(text), &token); err != nil {
		return Token{}, ErrCode
	}
	return Token{token.ID, token.Secret}, nil
}

// ParseTokenCode reads the code printed by the commands that allow control.
func ParseTokenCode(code string) (Token, error) {
	decoded, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(code), ""))
	if err != nil {
		return Token{}, ErrCode
	}
	token, err := parseToken(string(decoded))
	if err != nil || (Connection{TokenID: token.ID, Secret: token.Secret}).validate() != nil {
		return Token{}, ErrCode
	}
	return token, nil
}
