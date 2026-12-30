package truenas

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/Mati-l33t/magirack/internal/bounds"
	"github.com/Mati-l33t/magirack/internal/certificate"
	"github.com/Mati-l33t/magirack/internal/nas"
)

const (
	apiPath     = "/api/current"
	dialTimeout = 10 * time.Second
	callTimeout = 30 * time.Second
	maxMessage  = 16 << 20
	// waitingEvents are kept while a report is being made. Newer ones replace older ones soon.
	waitingEvents = 8
)

// callError is the answer to a call that did not work, for example because this
// version of TrueNAS does not have the method.
type callError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    struct {
		Reason string `json:"reason"`
	} `json:"data"`
}

func (e *callError) Error() string {
	return strings.TrimSpace(e.Message + " " + e.Data.Reason)
}

// message is an answer to a call or, without an ID, an event.
type message struct {
	ID     *int            `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *callError      `json:"error"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

type event struct {
	Collection string          `json:"collection"`
	Fields     json.RawMessage `json:"fields"`
}

// session is one open connection. It speaks JSON-RPC 2.0 over a WebSocket.
type session struct {
	wire   *websocket.Conn
	events chan event
	// ended is closed when the connection is gone.
	ended chan struct{}

	mu      sync.Mutex
	last    int
	waiting map[int]chan message
	// listeners get every event of their collection, by its name. The others share a short queue.
	listeners map[string]listener
}

// listener must not wait for anything, because the connection waits for it.
type listener struct {
	receive func(fields json.RawMessage)
	ended   func()
}

func (s *session) listen(collection string, new listener) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.listeners[collection] = new
}

func (s *session) ignore(collection string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.listeners, collection)
}

func dial(ctx context.Context, client *http.Client, address string) (*session, error) {
	ctx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()
	wire, response, err := websocket.Dial(ctx, address+apiPath, &websocket.DialOptions{HTTPClient: client})
	switch {
	case err == nil:
	case errors.Is(err, certificate.ErrChanged):
		return nil, fmt.Errorf("%w: %w", nas.ErrIdentity, err)
	case response != nil && response.StatusCode == http.StatusNotFound:
		return nil, ErrOld
	case response != nil:
		return nil, fmt.Errorf("%w: status %d", nas.ErrReport, response.StatusCode)
	default:
		return nil, fmt.Errorf("%w: %w", nas.ErrUnreachable, err)
	}
	wire.SetReadLimit(maxMessage)
	return &session{
		wire: wire, events: make(chan event, waitingEvents), ended: make(chan struct{}), waiting: map[int]chan message{},
		listeners: map[string]listener{},
	}, nil
}

// close ends the connection and waits until nothing reads from it.
func (s *session) close() {
	s.wire.CloseNow()
	<-s.ended
}

// read passes on what arrives until the connection ends.
func (s *session) read(ctx context.Context) {
	defer close(s.ended)
	for {
		_, data, err := s.wire.Read(ctx)
		if err != nil {
			return
		}
		var received message
		if err := decode(data, &received); err != nil {
			continue
		}
		if received.ID != nil {
			s.mu.Lock()
			answer := s.waiting[*received.ID]
			delete(s.waiting, *received.ID)
			s.mu.Unlock()
			if answer != nil {
				answer <- received
			}
			continue
		}
		var news event
		if decode(received.Params, &news) != nil {
			continue
		}
		s.mu.Lock()
		listener, wanted := s.listeners[news.Collection]
		s.mu.Unlock()
		switch {
		case received.Method == "notify_unsubscribed" && wanted:
			s.ignore(news.Collection)
			listener.ended()
			continue
		case received.Method != "collection_update":
			continue
		case wanted:
			listener.receive(news.Fields)
			continue
		}
		select {
		case s.events <- news:
		default:
			// The next one comes in two seconds.
		}
	}
}

// call waits for the answer to a method. The result can be nil.
func (s *session) call(ctx context.Context, result any, method string, params ...any) error {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	answer := make(chan message, 1)
	s.mu.Lock()
	s.last++
	id := s.last
	s.waiting[id] = answer
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.waiting, id)
	}()

	if params == nil {
		params = []any{}
	}
	request, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	if err != nil {
		return err
	}
	if err := s.wire.Write(ctx, websocket.MessageText, request); err != nil {
		// The error could contain the request, and with it the key.
		return fmt.Errorf("%s: %w", method, nas.ErrUnreachable)
	}
	select {
	case received := <-answer:
		if received.Error != nil {
			return fmt.Errorf("%s: %w", method, received.Error)
		}
		if result == nil {
			return nil
		}
		if err := decode(received.Result, result); err != nil {
			return fmt.Errorf("%s: %w", method, err)
		}
		return nil
	case <-s.ended:
		return fmt.Errorf("%s: %w", method, nas.ErrUnreachable)
	case <-ctx.Done():
		return fmt.Errorf("%s: %w: %w", method, nas.ErrUnreachable, ctx.Err())
	}
}

// decode keeps the rest when a single value is of another kind than expected.
func decode(data []byte, target any) error {
	err := bounds.Decode(data, target)
	var odd *json.UnmarshalTypeError
	if errors.As(err, &odd) && odd.Field != "" {
		return nil
	}
	return err
}
