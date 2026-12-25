// Package truenastest simulates the API of a TrueNAS server for tests.
package truenastest

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/Mati-l33t/magirack/internal/certificate"
)

const (
	User = "magirack"
	Key  = "1-simulated"

	// The second user may start and stop.
	ControlUser = "magirack-control"
	ControlKey  = "2-simulated"

	// logs is an event with options. Its answer is a list, and every entry is sent once.
	logs = "app.container_log_follow"
)

// Server answers calls with its values.
type Server struct {
	*httptest.Server
	// Every is the time between two live values.
	Every time.Duration

	mu      sync.Mutex
	answers map[string]string
	params  map[string]string
	wires   []*websocket.Conn
}

// Handler returns a server that is not listening yet. Answers are JSON by the
// name of the method, and live values by the name of the event.
func Handler(answers map[string]string) *Server {
	server := &Server{Every: 10 * time.Millisecond, answers: map[string]string{}, params: map[string]string{}}
	for method, answer := range answers {
		server.answers[method] = answer
	}
	return server
}

// Start listens on this computer with a certificate that nobody knows.
func Start(answers map[string]string) *Server {
	server := Handler(answers)
	server.Server = httptest.NewTLSServer(server)
	return server
}

func (s *Server) Fingerprint() string {
	return certificate.Fingerprint(s.Certificate())
}

// Set changes an answer. An empty one makes the method unknown.
func (s *Server) Set(method, answer string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.answers[method] = answer
}

// Params returns what the method was last called with.
func (s *Server) Params(method string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.params[method]
}

// HangUp ends all connections, as when the server restarts.
func (s *Server) HangUp() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, wire := range s.wires {
		wire.CloseNow()
	}
	s.wires = nil
}

type request struct {
	ID     int             `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/api/current" {
		http.NotFound(w, r)
		return
	}
	wire, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer wire.CloseNow()
	s.mu.Lock()
	s.wires = append(s.wires, wire)
	s.mu.Unlock()
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	signedIn := false
	for {
		_, data, err := wire.Read(ctx)
		if err != nil {
			return
		}
		var call request
		if json.Unmarshal(data, &call) != nil {
			return
		}
		answer := s.answer(call, &signedIn)
		if wire.Write(ctx, websocket.MessageText, answer) != nil {
			return
		}
		var names []string
		if call.Method == "core.subscribe" && signedIn && json.Unmarshal(call.Params, &names) == nil && len(names) == 1 {
			if strings.HasPrefix(names[0], logs+":") {
				go s.sendLog(ctx, wire, names[0])
			} else {
				go s.send(ctx, wire, names[0])
			}
		}
	}
}

func (s *Server) answer(call request, signedIn *bool) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.params[call.Method] = string(call.Params)
	result, known := s.answers[call.Method]
	switch call.Method {
	case "auth.login_ex":
		var login []struct {
			Mechanism string `json:"mechanism"`
			User      string `json:"username"`
			Key       string `json:"api_key"`
		}
		*signedIn = json.Unmarshal(call.Params, &login) == nil && len(login) == 1 &&
			login[0].Mechanism == "API_KEY_PLAIN" &&
			(login[0].User == User && login[0].Key == Key || login[0].User == ControlUser && login[0].Key == ControlKey)
		result, known = `{"response_type":"AUTH_ERR"}`, true
		if *signedIn {
			result = `{"response_type":"SUCCESS","user_info":null,"authenticator":"LEVEL_1"}`
		}
	case "core.subscribe":
		result, known = `"subscription"`, *signedIn
	default:
		known = known && result != "" && *signedIn
	}
	reply := map[string]any{"jsonrpc": "2.0", "id": call.ID, "result": json.RawMessage(result)}
	if !known {
		delete(reply, "result")
		reply["error"] = map[string]any{"code": -32601, "message": "Method not found", "data": nil}
	}
	data, _ := json.Marshal(reply)
	return data
}

// sendLog ends the subscription after the last line, as when the container stops.
func (s *Server) sendLog(ctx context.Context, wire *websocket.Conn, name string) {
	s.mu.Lock()
	var lines []json.RawMessage
	json.Unmarshal([]byte(s.answers[logs]), &lines)
	s.mu.Unlock()
	for _, fields := range lines {
		if notify(ctx, wire, "collection_update", map[string]any{"msg": "added", "collection": name, "fields": fields}) != nil {
			return
		}
	}
	notify(ctx, wire, "notify_unsubscribed", map[string]any{"collection": name, "error": nil})
}

func notify(ctx context.Context, wire *websocket.Conn, method string, params map[string]any) error {
	data, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "method": method, "params": params})
	if err != nil {
		return err
	}
	return wire.Write(ctx, websocket.MessageText, data)
}

func (s *Server) send(ctx context.Context, wire *websocket.Conn, name string) {
	tick := time.NewTicker(s.Every)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		s.mu.Lock()
		fields := s.answers[name]
		s.mu.Unlock()
		if fields == "" {
			continue
		}
		if notify(ctx, wire, "collection_update", map[string]any{"msg": "added", "collection": name, "fields": json.RawMessage(fields)}) != nil {
			return
		}
	}
}
