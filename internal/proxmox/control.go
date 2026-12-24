package proxmox

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
)

const powerPrivilege = "VM.PowerMgmt"

// ErrNoControl means that a token works, but may not start or stop guests.
var ErrNoControl = errors.New("the API token may not start and stop guests")

var powerActions = []string{"start", "shutdown", "reboot", "stop"}

// Controller starts and stops guests. It uses a token of its own, so the one
// for reading stays read only.
type Controller struct {
	client *Client
}

// NewController reaches the same server as the connection for reading.
func NewController(connection Connection, token Token) (*Controller, error) {
	connection.TokenID, connection.Secret = token.ID, token.Secret
	client, err := New(connection)
	if err != nil {
		return nil, err
	}
	return &Controller{client}, nil
}

// Test checks the permissions of the token without changing anything.
func (c *Controller) Test(ctx context.Context) error {
	allowed, err := c.client.allowed(ctx, powerPrivilege)
	if err == nil && !allowed {
		return ErrNoControl
	}
	return err
}

// allowed tells whether the token has a privilege for all guests.
func (c *Client) allowed(ctx context.Context, privilege string) (bool, error) {
	var permissions map[string]map[string]Number
	err := c.get(ctx, "/access/permissions", url.Values{"path": {"/vms"}}, &permissions)
	_, allowed := permissions["/vms"][privilege]
	return allowed, err
}

// Power starts a task for one guest and returns its ID.
func (c *Controller) Power(ctx context.Context, node, kind string, guest int, action string) (task string, err error) {
	if !slices.Contains(powerActions, action) || kind != KindVM && kind != KindLXC {
		return "", fmt.Errorf("unknown action %q", action)
	}
	path := fmt.Sprintf("/nodes/%s/%s/%d/status/%s", url.PathEscape(node), kind, guest, action)
	if action == "stop" {
		// Ends a shutdown that hangs, which would block the stop otherwise.
		err = c.client.request(ctx, http.MethodPost, path, url.Values{"overrule-shutdown": {"1"}}, &task)
		var status StatusError
		if !errors.As(err, &status) || status.Code != http.StatusBadRequest {
			return task, err
		}
		// Proxmox before 8.1 does not know the option.
	}
	err = c.client.request(ctx, http.MethodPost, path, url.Values{}, &task)
	return task, err
}
