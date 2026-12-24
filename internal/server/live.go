package server

import (
	"context"
	"net/http"
	"time"

	"github.com/coder/websocket"
)

const (
	writeTimeout = 10 * time.Second
	// recheckEvery limits how long a connection outlives its session.
	recheckEvery = 30 * time.Second

	statusSignedOut websocket.StatusCode = 4001
)

// live streams samples to one browser.
func (s *Server) live(w http.ResponseWriter, r *http.Request) {
	connection, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		CompressionMode: websocket.CompressionContextTakeover,
		Subprotocols:    []string{socketProtocol},
	})
	if err != nil {
		s.Log.Debug("opening a live connection", "error", err)
		return
	}
	defer connection.CloseNow()
	// The browser never sends anything, so reading only notices when it leaves.
	ctx := connection.CloseRead(r.Context())

	messages, cancel := s.Monitor.Subscribe()
	defer cancel()
	recheck := time.NewTicker(recheckEvery)
	defer recheck.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-recheck.C:
			if !s.validSession(r) {
				connection.Close(statusSignedOut, "signed out")
				return
			}
			if err := within(ctx, connection.Ping); err != nil {
				return
			}
		case message, open := <-messages:
			if !open {
				connection.Close(websocket.StatusPolicyViolation, "too slow")
				return
			}
			err := within(ctx, func(ctx context.Context) error {
				return connection.Write(ctx, websocket.MessageText, message)
			})
			if err != nil {
				return
			}
		}
	}
}

func within(ctx context.Context, action func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	return action(ctx)
}
