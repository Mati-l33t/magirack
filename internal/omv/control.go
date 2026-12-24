package omv

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"slices"
)

// Actions have the same names as in Proxmox. To shut down asks the system to
// end by itself, while stop is like pulling the power cord.
var actions = []string{"start", "shutdown", "reboot", "stop"}

const (
	KindContainer = "container"
	KindVM        = "vm"
	KindLXC       = "lxc"

	kindCheck = "check"
	maxAnswer = 64 << 10
)

// RefusedError is the reason why the server did not do what was asked.
type RefusedError struct {
	Reason string
}

func (e RefusedError) Error() string {
	return e.Reason
}

// Order names one container or machine and what to do with it.
type Order struct {
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Action string `json:"action"`
}

func (o Order) valid() bool {
	return slices.Contains([]string{KindContainer, KindVM, KindLXC}, o.Kind) && o.Name != "" && slices.Contains(actions, o.Action)
}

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
	return c.send(ctx, Order{Kind: kindCheck})
}

// Do returns once Docker is done. Virtual machines only confirm the request.
func (c *Controller) Do(ctx context.Context, order Order) error {
	if !order.valid() {
		return RefusedError{"Unknown action"}
	}
	return c.send(ctx, order)
}

func (c *Controller) send(ctx context.Context, order Order) error {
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
		return fmt.Errorf("%w: %w", ErrReport, err)
	}
	session.Stdin = bytes.NewReader(append(line, '\n'))
	output, err := session.StdoutPipe()
	if err != nil {
		return err
	}
	if err := session.Start("control"); err != nil {
		return fmt.Errorf("%w: %w", ErrReport, err)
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
		return fmt.Errorf("%w: %w", ErrReport, err)
	}
	if !result.Done {
		return RefusedError{result.Error}
	}
	return nil
}
