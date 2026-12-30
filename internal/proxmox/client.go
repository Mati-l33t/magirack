// Package proxmox is a client for the Proxmox VE API.
package proxmox

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Mati-l33t/magirack/internal/bounds"
	"github.com/Mati-l33t/magirack/internal/certificate"
)

const (
	requestTimeout  = 15 * time.Second
	maxResponseSize = 32 << 20
)

var (
	ErrUnauthorized = errors.New("the API token was rejected")
	ErrForbidden    = errors.New("the API token lacks permission")
)

// StatusError is an answer that is not a success.
type StatusError struct {
	path   string
	Code   int
	status string
}

func (e StatusError) Error() string {
	return e.path + ": " + e.status
}

// Reason is the explanation that Proxmox gives, for example "VM 100 not running".
func (e StatusError) Reason() string {
	return strings.TrimSpace(strings.TrimPrefix(e.status, strconv.Itoa(e.Code)))
}

// Client only reads. A Controller is needed to change something.
type Client struct {
	base  string
	token string
	http  *http.Client
}

func New(connection Connection) (*Client, error) {
	if err := connection.validate(); err != nil {
		return nil, err
	}
	transport, err := newTransport(connection)
	if err != nil {
		return nil, err
	}
	transport.MaxConnsPerHost = 4
	return &Client{
		base:  connection.URL + "/api2/json",
		token: "PVEAPIToken=" + connection.TokenID + "=" + connection.Secret,
		http: &http.Client{
			Transport: transport,
			Timeout:   requestTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

func newTransport(connection Connection) (*http.Transport, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	if connection.Fingerprint != "" {
		pinned, err := certificate.Pin(connection.Fingerprint)
		if err != nil {
			return nil, err
		}
		transport.TLSClientConfig = pinned
	}
	return transport, nil
}

// URL is the address of the server.
func (c *Client) URL() string {
	return c.base
}

func (c *Client) get(ctx context.Context, path string, query url.Values, result any) error {
	return c.request(ctx, http.MethodGet, path, query, result)
}

func (c *Client) request(ctx context.Context, method, path string, values url.Values, result any) error {
	address := c.base + path
	var form io.Reader
	if method == http.MethodGet {
		if len(values) > 0 {
			address += "?" + values.Encode()
		}
	} else {
		form = strings.NewReader(values.Encode())
	}
	request, err := http.NewRequestWithContext(ctx, method, address, form)
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", c.token)
	if form != nil {
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}

	response, err := c.http.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseSize))
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}

	switch response.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return ErrUnauthorized
	case http.StatusForbidden:
		return fmt.Errorf("%s: %w", path, ErrForbidden)
	default:
		return StatusError{path, response.StatusCode, response.Status}
	}

	envelope := struct {
		Data any `json:"data"`
	}{result}
	if err := bounds.Decode(body, &envelope); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}
