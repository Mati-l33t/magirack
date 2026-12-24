package proxmox

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const (
	defaultPort  = "8006"
	probeTimeout = 8 * time.Second
)

var (
	ErrFingerprint = errors.New("the server certificate does not match the saved fingerprint")
	ErrCode        = errors.New("this is not a complete connection code")
	ErrAddress     = errors.New("the address has to look like 192.0.2.10 or https://pve.example:8006")
	ErrToken       = errors.New("the token ID has to look like magirack@pve!monitor, together with its secret")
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
	if _, err := decodeFingerprint(fingerprint); !found || err != nil {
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

func decodeFingerprint(text string) ([]byte, error) {
	fingerprint, err := hex.DecodeString(strings.ReplaceAll(strings.TrimSpace(text), ":", ""))
	if err != nil || len(fingerprint) != sha256.Size {
		return nil, errors.New("the certificate fingerprint has to be a SHA-256 value")
	}
	return fingerprint, nil
}

// Fingerprint formats a certificate fingerprint the way Proxmox shows it.
func Fingerprint(certificate *x509.Certificate) string {
	sum := sha256.Sum256(certificate.Raw)
	pairs := make([]string, len(sum))
	for index, value := range sum {
		pairs[index] = strings.ToUpper(hex.EncodeToString([]byte{value}))
	}
	return strings.Join(pairs, ":")
}

// pinnedTLS accepts exactly one certificate instead of checking who signed it,
// because Proxmox signs its own certificate by default.
func pinnedTLS(fingerprint string) (*tls.Config, error) {
	want, err := decodeFingerprint(fingerprint)
	if err != nil {
		return nil, err
	}
	return &tls.Config{
		MinVersion:         tls.VersionTLS12,
		InsecureSkipVerify: true,
		VerifyConnection: func(state tls.ConnectionState) error {
			if sha256.Sum256(state.PeerCertificates[0].Raw) != [sha256.Size]byte(want) {
				return ErrFingerprint
			}
			return nil
		},
	}, nil
}

// Probe reads the certificate of a server without sending anything secret.
// Trusted tells whether an authority known to the system has signed it.
func Probe(ctx context.Context, address string) (fingerprint string, trusted bool, err error) {
	target, err := url.Parse(address)
	if err != nil {
		return "", false, err
	}
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	dialer := tls.Dialer{Config: &tls.Config{InsecureSkipVerify: true}}
	connection, err := dialer.DialContext(ctx, "tcp", target.Host)
	if err != nil {
		return "", false, err
	}
	defer connection.Close()

	chain := connection.(*tls.Conn).ConnectionState().PeerCertificates
	intermediates := x509.NewCertPool()
	for _, certificate := range chain[1:] {
		intermediates.AddCert(certificate)
	}
	_, unknown := chain[0].Verify(x509.VerifyOptions{DNSName: target.Hostname(), Intermediates: intermediates})
	return Fingerprint(chain[0]), unknown == nil, nil
}
