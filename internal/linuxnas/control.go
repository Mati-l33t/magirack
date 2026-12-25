package linuxnas

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/Mati-l33t/magirack/internal/nas"
)

const (
	kindCheck = "check"
	maxAnswer = 64 << 10
)

// Controller starts and stops containers and machines. It uses an account and
// a key of its own, so the ones for reading stay read only.
type Controller struct {
	client *Client
}

func NewController(connection Connection, key string) (*Controller, error) {
	client, err := newClient(connection, key, controlUser)
	if err != nil {
		return nil, err
	}
	return &Controller{client}, nil
}

// Test checks the connection without changing anything.
func (c *Controller) Test(ctx context.Context) error {
	return c.send(ctx, nas.Order{Kind: kindCheck})
}

// Do returns once Docker is done. Virtual machines only confirm the request.
func (c *Controller) Do(ctx context.Context, order nas.Order) error {
	if !order.Valid() {
		return nas.RefusedError{Reason: "Unknown action"}
	}
	return c.send(ctx, order)
}

func (c *Controller) send(ctx context.Context, order nas.Order) error {
	line, err := json.Marshal(order)
	if err != nil {
		return err
	}
	_, client, err := c.client.dial(ctx)
	if err != nil {
		return err
	}
	defer client.Close()
	defer context.AfterFunc(ctx, func() { client.Close() })()

	session, err := client.NewSession()
	if err != nil {
		return fmt.Errorf("%w: %w", nas.ErrReport, err)
	}
	session.Stdin = bytes.NewReader(append(line, '\n'))
	output, err := session.StdoutPipe()
	if err != nil {
		return err
	}
	if err := session.Start("control"); err != nil {
		return fmt.Errorf("%w: %w", nas.ErrReport, err)
	}
	answer, err := io.ReadAll(io.LimitReader(output, maxAnswer))
	if err != nil || ctx.Err() != nil {
		return firstError(ctx.Err(), err)
	}
	var result struct {
		Done  bool   `json:"done"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(answer, &result); err != nil {
		return fmt.Errorf("%w: %w", nas.ErrReport, err)
	}
	if !result.Done {
		return nas.RefusedError{Reason: result.Error}
	}
	return nil
}
