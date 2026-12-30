// Package address completes the addresses of servers that people type by hand.
package address

import (
	"errors"
	"net"
	"net/netip"
	"net/url"
	"strings"
)

var ErrAddress = errors.New("this is not the address of a server")

// Complete adds the scheme and the port. The result always starts with https.
func Complete(text, defaultPort string) (string, error) {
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
