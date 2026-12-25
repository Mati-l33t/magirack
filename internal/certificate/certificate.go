// Package certificate recognizes servers that sign their own certificates.
package certificate

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"net/url"
	"strings"
	"time"
)

const probeTimeout = 8 * time.Second

var ErrChanged = errors.New("the server certificate does not match the saved fingerprint")

// Decode reads a fingerprint in the usual form, "AB:CD".
func Decode(text string) ([]byte, error) {
	fingerprint, err := hex.DecodeString(strings.ReplaceAll(strings.TrimSpace(text), ":", ""))
	if err != nil || len(fingerprint) != sha256.Size {
		return nil, errors.New("the certificate fingerprint has to be a SHA-256 value")
	}
	return fingerprint, nil
}

// Fingerprint formats a certificate fingerprint the way servers show it.
func Fingerprint(certificate *x509.Certificate) string {
	sum := sha256.Sum256(certificate.Raw)
	pairs := make([]string, len(sum))
	for index, value := range sum {
		pairs[index] = strings.ToUpper(hex.EncodeToString([]byte{value}))
	}
	return strings.Join(pairs, ":")
}

// Pin accepts exactly one certificate instead of checking who signed it,
// because most servers at home sign their own.
func Pin(fingerprint string) (*tls.Config, error) {
	want, err := Decode(fingerprint)
	if err != nil {
		return nil, err
	}
	return &tls.Config{
		MinVersion:         tls.VersionTLS12,
		InsecureSkipVerify: true,
		VerifyConnection: func(state tls.ConnectionState) error {
			if sha256.Sum256(state.PeerCertificates[0].Raw) != [sha256.Size]byte(want) {
				return ErrChanged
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
