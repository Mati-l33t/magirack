package pbs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/Mati-l33t/magirack/internal/bounds"
	"github.com/Mati-l33t/magirack/internal/certificate"
	"github.com/Mati-l33t/magirack/internal/nas"
)

const (
	// requestTimeout is for requests without a limit of their own.
	requestTimeout  = 20 * time.Second
	maxResponseSize = 8 << 20
	// maxListSize is for lists that are read one entry after the other.
	maxListSize = 64 << 20

	// The load changes all the time, the rest seldom or takes the server longer.
	loadInterval   = 4 * time.Second
	storesInterval = time.Minute
	seldomInterval = 10 * time.Minute
	// failuresAllowed is how often in a row the server may not answer.
	failuresAllowed = 3
)

// errForbidden means that the token may not read something.
var errForbidden = errors.New("the token lacks permission")

// Client reads one Proxmox Backup Server.
type Client struct {
	connection Connection
	http       *http.Client
	host       string

	// listing guards the latest list of backups.
	listing  sync.Mutex
	list     nas.BackupList
	listedAt time.Time
}

func New(connection Connection) (*Client, error) {
	if err := connection.validate(); err != nil {
		return nil, err
	}
	address, err := url.Parse(connection.URL)
	if err != nil {
		return nil, ErrAddress
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.MaxConnsPerHost = 3
	if connection.Fingerprint != "" {
		if transport.TLSClientConfig, err = certificate.Pin(connection.Fingerprint); err != nil {
			return nil, err
		}
	}
	return &Client{
		connection: connection,
		host:       address.Hostname(),
		http: &http.Client{
			Transport: transport,
			// Another address must not get the token.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

func (c *Client) System() string {
	return nas.BackupServer
}

// Watch passes on reports until the context ends or the server does not answer any more.
func (c *Client) Watch(ctx context.Context, received func(address string, report nas.Report)) error {
	defer c.http.CloseIdleConnections()
	var state state
	failures := 0
	for {
		err := c.refresh(ctx, &state)
		switch {
		case err == nil:
			failures = 0
			report := state.report()
			bounds.Clamp(&report)
			received(c.host, report)
		case ctx.Err() != nil:
			return ctx.Err()
		case failures+1 >= failuresAllowed, state.node == nil, !errors.Is(err, nas.ErrUnreachable):
			return err
		default:
			failures++
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(loadInterval):
		}
	}
}

// get reads one part of the API.
func (c *Client) get(ctx context.Context, path string, query url.Values, result any) error {
	return c.read(ctx, path, query, func(body io.Reader) error {
		answer, err := io.ReadAll(io.LimitReader(body, maxResponseSize))
		if err != nil {
			return err
		}
		return bounds.Decode(answer, &struct {
			Data any `json:"data"`
		}{result})
	})
}

// each reads a list that can be long. Its entries are never in the memory
// together, and it ends when use returns an error.
func each[T any](ctx context.Context, c *Client, path string, query url.Values, use func(T) error) error {
	return c.read(ctx, path, query, func(body io.Reader) error {
		decoder := json.NewDecoder(io.LimitReader(body, maxListSize))
		if err := expect(decoder, json.Delim('{')); err != nil {
			return err
		}
		for decoder.More() {
			name, err := decoder.Token()
			if err != nil {
				return err
			}
			if name != "data" {
				if err := decoder.Decode(new(json.RawMessage)); err != nil {
					return err
				}
				continue
			}
			if err := expect(decoder, json.Delim('[')); err != nil {
				return err
			}
			for decoder.More() {
				var entry T
				if err := decoder.Decode(&entry); err != nil {
					return err
				}
				if err := use(entry); err != nil {
					return err
				}
			}
			if err := expect(decoder, json.Delim(']')); err != nil {
				return err
			}
		}
		return expect(decoder, json.Delim('}'))
	})
}

func expect(decoder *json.Decoder, want json.Delim) error {
	if token, err := decoder.Token(); err != nil {
		return err
	} else if token != want {
		return fmt.Errorf("%v instead of %v", token, want)
	}
	return nil
}

// read opens one part of the API.
func (c *Client) read(ctx context.Context, path string, query url.Values, use func(body io.Reader) error) error {
	if _, limited := ctx.Deadline(); !limited {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, requestTimeout)
		defer cancel()
	}
	address := c.connection.URL + "/api2/json/" + path
	if len(query) > 0 {
		address += "?" + query.Encode()
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "PBSAPIToken="+c.connection.TokenID+":"+c.connection.Secret)
	response, err := c.http.Do(request)
	if err != nil {
		if errors.Is(err, certificate.ErrChanged) {
			return fmt.Errorf("%w: %w", nas.ErrIdentity, err)
		}
		return fmt.Errorf("%w: %w", nas.ErrUnreachable, err)
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return nas.ErrUnauthorized
	case http.StatusForbidden:
		return fmt.Errorf("%w: %s: %w", nas.ErrReport, path, errForbidden)
	default:
		return fmt.Errorf("%w: %s: %s", nas.ErrReport, path, response.Status)
	}
	if err := use(response.Body); err != nil {
		return fmt.Errorf("%w: %s: %w", nas.ErrReport, path, err)
	}
	return nil
}
