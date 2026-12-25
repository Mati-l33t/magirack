package truenas

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Mati-l33t/magirack/internal/bounds"
	"github.com/Mati-l33t/magirack/internal/certificate"
	"github.com/Mati-l33t/magirack/internal/nas"
)

const (
	// silence is how long the live values may stay away. They come every two seconds.
	silence = 30 * time.Second

	eventLive = "reporting.realtime"
	eventApps = "app.stats"
)

// TrueNAS sends these events when something is out of date. Not every version has all of them.
var (
	appChanges     = []string{"app.query", "vm.query", "virt.instance.query", "container.query"}
	storageChanges = []string{"pool.query", "disk.query", "zfs.pool.scan", "alert.list"}
)

// Client reads one TrueNAS server.
type Client struct {
	connection Connection
	http       *http.Client
	host       string

	mu sync.Mutex
	// watching is what Watch has open at the moment, or nil.
	watching *watching
}

type watching struct {
	facts *facts
	logs  *appLogs
}

func New(connection Connection) (*Client, error) {
	if err := connection.validate(); err != nil {
		return nil, err
	}
	address, err := url.Parse(connection.URL)
	if err != nil {
		return nil, ErrAddress
	}
	transport := &http.Transport{TLSHandshakeTimeout: dialTimeout}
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
			// Another address could be one without encryption.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

func (c *Client) System() string {
	return nas.TrueNAS
}

// Watch passes on reports until the context ends or the connection breaks.
func (c *Client) Watch(ctx context.Context, received func(address string, report nas.Report)) error {
	var background sync.WaitGroup
	defer background.Wait()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	api, err := c.open(ctx)
	if err != nil {
		return err
	}
	defer api.close()
	facts := newFacts(c.connection.User)
	if err := facts.start(ctx, api); err != nil {
		return err
	}
	if err := api.call(ctx, nil, "core.subscribe", eventLive); err != nil {
		return refused(err)
	}
	// Without the others, only the load of the apps is missing, or changes show up later.
	hurry := func(names []string, changed chan struct{}) {
		for _, name := range names {
			api.listen(name, listener{receive: func(json.RawMessage) { signal(changed) }, ended: func() {}})
		}
	}
	hurry(appChanges, facts.appsChanged)
	hurry(storageChanges, facts.storageChanged)
	for _, name := range slices.Concat([]string{eventApps}, appChanges, storageChanges) {
		if err := gone(api.call(ctx, nil, "core.subscribe", name)); err != nil {
			return err
		}
	}
	background.Go(func() { facts.refresh(ctx, api) })
	logs := newAppLogs(api)
	background.Go(func() { logs.tidy(ctx) })
	c.setWatching(&watching{facts, logs})
	defer c.setWatching(nil)

	quiet := time.NewTimer(silence)
	defer quiet.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-api.ended:
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("%w: the connection ended", nas.ErrUnreachable)
		case <-quiet.C:
			return fmt.Errorf("%w: no live values", nas.ErrReport)
		case news := <-api.events:
			// The name can be followed by options.
			switch name, _, _ := strings.Cut(news.Collection, ":"); name {
			case eventLive:
				var live live
				if err := decode(news.Fields, &live); err != nil {
					continue
				}
				quiet.Reset(silence)
				report := facts.report(live)
				bounds.Clamp(&report)
				received(c.host, report)
			case eventApps:
				var load []appLoad
				if err := decode(news.Fields, &load); err == nil {
					facts.setLoad(load)
				}
			}
		}
	}
}

func (c *Client) setWatching(current *watching) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.watching = current
}

// AppLog returns what an app wrote lately. It uses the connection of Watch.
func (c *Client) AppLog(ctx context.Context, name string) ([]nas.LogLine, error) {
	c.mu.Lock()
	current := c.watching
	c.mu.Unlock()
	if current == nil {
		return nil, nas.ErrUnreachable
	}
	return current.logs.read(ctx, name, current.facts.workloads(name))
}

// open connects and signs in. The session has to be closed.
func (c *Client) open(ctx context.Context) (*session, error) {
	api, err := dial(ctx, c.http, c.connection.URL)
	if err != nil {
		return nil, err
	}
	go api.read(ctx)
	if err := c.signIn(ctx, api); err != nil {
		api.close()
		return nil, err
	}
	return api, nil
}

func (c *Client) signIn(ctx context.Context, api *session) error {
	var answer struct {
		Type string `json:"response_type"`
	}
	err := api.call(ctx, &answer, "auth.login_ex", map[string]any{
		"mechanism": "API_KEY_PLAIN", "username": c.connection.User, "api_key": c.connection.Key,
		"login_options": map[string]any{"user_info": false},
	})
	if err != nil {
		return refused(err)
	}
	if answer.Type != "SUCCESS" {
		return fmt.Errorf("%w: %s", nas.ErrUnauthorized, answer.Type)
	}
	return nil
}

// refused marks an answer that is an error as a problem with the report.
func refused(err error) error {
	var answer *callError
	if errors.As(err, &answer) {
		return fmt.Errorf("%w: %w", nas.ErrReport, err)
	}
	return err
}
