// Package websites finds out whether websites answer and how long their
// certificates are valid.
package websites

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	timeout       = 10 * time.Second
	mostRedirects = 10
	longestURL    = 1000
)

// ErrAddress is returned for something that is not the address of a website.
var ErrAddress = errors.New("enter an address like https://cloud.example.com or 192.168.1.10:8080")

var errRedirects = errors.New("too many redirects")

// Site is a website to watch.
type Site struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url"`
	// OwnCertificate is true when nobody known had signed the certificate from
	// the beginning. Then only its end matters.
	OwnCertificate bool `json:"ownCertificate"`
	Icons
}

// Icons are the IDs of the pictures of a website.
type Icons struct {
	// Icon is the choice of the owner, or empty.
	Icon string `json:"icon,omitempty"`
	// SiteIcon is what the website itself shows in a browser, or empty.
	SiteIcon string `json:"siteIcon,omitempty"`
}

// Shown returns the address without the part behind it that can have a secret.
func (s Site) Shown() string {
	address, _, _ := strings.Cut(s.URL, "?")
	return address
}

// Answer is what a website that works tells.
type Answer struct {
	Delay time.Duration
	// Certificate is nil for a website without one.
	Certificate *Certificate
}

// Certificate is the one that ends first when the website leads to another address.
type Certificate struct {
	Begins, Ends time.Time
	// Trusted is true when a browser accepts it, apart from its age.
	Trusted bool
}

// StatusError is an answer that says that the website does not work.
type StatusError int

func (e StatusError) Error() string {
	return fmt.Sprintf("error %d", int(e))
}

// Parse returns the addresses that the owner can mean, the most likely one first.
func Parse(text string) ([]string, error) {
	text = strings.TrimSpace(text)
	candidates := []string{text}
	if !strings.Contains(text, "://") {
		candidates = []string{"https://" + text, "http://" + text}
	}
	for index, candidate := range candidates {
		address, err := url.Parse(candidate)
		if err != nil || address.Hostname() == "" || address.User != nil || len(candidate) > longestURL ||
			address.Scheme != "http" && address.Scheme != "https" {
			return nil, ErrAddress
		}
		address.Fragment, address.RawFragment = "", ""
		candidates[index] = address.String()
	}
	return candidates, nil
}

// Find checks the addresses one after the other and returns the first that answers.
func Find(ctx context.Context, addresses []string) (found string, answer Answer, err error) {
	for _, address := range addresses {
		var status StatusError
		if answer, err = Check(ctx, address); err == nil || errors.As(err, &status) {
			return address, answer, err
		}
	}
	return "", answer, err
}

// Check opens a website like a browser does for the first time.
func Check(ctx context.Context, address string) (Answer, error) {
	return check(ctx, address, (&border{}).dial)
}

func check(ctx context.Context, address string, dial dialer) (Answer, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var seen certificates
	page, err := url.Parse(address)
	if err != nil {
		return Answer{}, ErrAddress
	}
	started := time.Now()
	response, err := get(ctx, newClient(dial, &seen), page)
	if errors.Is(err, errInside) {
		// The website works. What it leads to at home stays closed for it.
		return Answer{Delay: time.Since(started), Certificate: seen.first()}, nil
	}
	if err != nil {
		return Answer{}, err
	}
	response.Body.Close()
	if isFailure(response.StatusCode) {
		return Answer{}, StatusError(response.StatusCode)
	}
	return Answer{Delay: time.Since(started), Certificate: seen.first()}, nil
}

type dialer func(ctx context.Context, network, address string) (net.Conn, error)

func newClient(dial dialer, seen *certificates) *http.Client {
	return &http.Client{
		Transport: &http.Transport{DisableKeepAlives: true, DialContext: dial, DialTLSContext: seen.dialer(dial)},
		CheckRedirect: func(next *http.Request, before []*http.Request) error {
			// The address before can have a secret.
			next.Header.Del("Referer")
			if len(before) > mostRedirects {
				return errRedirects
			}
			return nil
		},
	}
}

func get(ctx context.Context, client *http.Client, address *url.URL) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address.String(), nil)
	if err != nil {
		return nil, ErrAddress
	}
	request.Header.Set("User-Agent", "MagiRack")
	response, err := client.Do(request)
	if err != nil {
		// The error around it has the whole address, which can have a secret.
		var outer *url.Error
		if errors.As(err, &outer) {
			err = outer.Err
		}
		return nil, err
	}
	return response, nil
}

// isFailure tells whether a status means that the website is broken. A website
// that asks for a login, or refuses a visitor without a browser, works.
func isFailure(status int) bool {
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusMethodNotAllowed, http.StatusNotAcceptable, http.StatusTooManyRequests:
		return false
	default:
		return status >= http.StatusBadRequest
	}
}

// certificates collects those of all addresses that one check comes across.
type certificates struct {
	mu   sync.Mutex
	list []Certificate
}

func (c *certificates) first() *Certificate {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.list) == 0 {
		return nil
	}
	first := c.list[0]
	for _, other := range c.list[1:] {
		trusted := first.Trusted && other.Trusted
		if other.Ends.Before(first.Ends) {
			first = other
		}
		first.Trusted = trusted
	}
	return &first
}

// dial takes a name with a dot as complete. Otherwise the resolver would try it
// with the domain of the network behind it, and a typing error could lead to
// another website that answers for every name.
func dial(ctx context.Context, network, address string) (net.Conn, error) {
	return dialWith(ctx, new(net.Dialer), network, address)
}

func dialWith(ctx context.Context, dialer *net.Dialer, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	return dialer.DialContext(ctx, network, net.JoinHostPort(complete(host), port))
}

func complete(host string) string {
	if _, err := netip.ParseAddr(host); err == nil || !strings.Contains(host, ".") || strings.HasSuffix(host, ".") {
		return host
	}
	return host + "."
}

// dialer accepts every certificate, because judging it is the purpose. The
// check sends nothing that has to stay secret.
func (c *certificates) dialer(dial dialer) dialer {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		plain, err := dial(ctx, network, address)
		if err != nil {
			return nil, err
		}
		conn := tls.Client(plain, &tls.Config{ServerName: host, InsecureSkipVerify: true})
		if err := conn.HandshakeContext(ctx); err != nil {
			plain.Close()
			return nil, handshakeError{err}
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		c.list = append(c.list, judge(conn.ConnectionState().PeerCertificates, host))
		return conn, nil
	}
}

type handshakeError struct{ error }

func (e handshakeError) Unwrap() error { return e.error }

func judge(chain []*x509.Certificate, host string) Certificate {
	leaf, others := chain[0], x509.NewCertPool()
	for _, certificate := range chain[1:] {
		others.AddCert(certificate)
	}
	// Its age is judged separately.
	moment := time.Now()
	if moment.Before(leaf.NotBefore) || moment.After(leaf.NotAfter) {
		moment = leaf.NotAfter
	}
	_, err := leaf.Verify(x509.VerifyOptions{DNSName: host, Intermediates: others, CurrentTime: moment})
	return Certificate{Begins: leaf.NotBefore, Ends: leaf.NotAfter, Trusted: err == nil}
}

// Reason says in a few words why a website does not work.
func Reason(err error) string {
	var status StatusError
	var unknown *net.DNSError
	var handshake handshakeError
	var slow net.Error
	switch {
	case errors.As(err, &status):
		return "Error " + fmt.Sprint(int(status))
	case errors.As(err, &unknown) && unknown.IsNotFound:
		return "Unknown name"
	case errors.Is(err, errRedirects):
		return "Too many redirects"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "Connection refused"
	case errors.As(err, &slow) && slow.Timeout():
		return "No answer"
	case errors.As(err, &handshake):
		return "No secure connection"
	default:
		return "No answer"
	}
}
