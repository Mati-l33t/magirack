package truenas

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Mati-l33t/magirack/internal/nas"
)

const (
	// controlUser is created by the commands for control.
	controlUser = "magirack-control"
	// jobEvery is the time between two looks at a running job.
	jobEvery = 500 * time.Millisecond
	// machinePatience is how long an order for a machine may still turn out to be refused.
	machinePatience = 4 * time.Second
	// shutdownTime is what a container gets to end by itself, in seconds.
	shutdownTime = 60
)

var (
	// controlRoles let a user start and stop. TrueNAS has nothing smaller.
	controlRoles = []string{"APPS_WRITE", "VM_WRITE"}
	// errorCode is in front of most reasons, for example "[EFAULT] ".
	errorCode = regexp.MustCompile(`^\[E\w+\] `)
)

// Key belongs to a user of TrueNAS.
type Key struct {
	User string `json:"user"`
	Key  string `json:"key"`
}

// ParseKey reads the code printed by the commands for control. It is the new
// key as TrueNAS describes it.
func ParseKey(code string) (Key, error) {
	decoded, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(code), ""))
	if err != nil {
		return Key{}, ErrCode
	}
	return parseKey(decoded)
}

func parseKey(data []byte) (Key, error) {
	var key struct {
		User string `json:"username"`
		Key  string `json:"key"`
	}
	if err := json.Unmarshal(data, &key); err != nil || key.User == "" || key.Key == "" {
		return Key{}, ErrCode
	}
	return Key{User: key.User, Key: key.Key}, nil
}

// Controller starts and stops apps, containers and virtual machines. It uses a
// user and a key of its own, so the ones for reading stay read only.
type Controller struct {
	client *Client
}

// NewController reaches the server of the connection with another key.
func NewController(connection Connection, key Key) (*Controller, error) {
	connection.User, connection.Key = key.User, key.Key
	client, err := New(connection)
	if err != nil {
		return nil, err
	}
	return &Controller{client}, nil
}

// Test checks the rights of the key without changing anything.
func (c *Controller) Test(ctx context.Context) error {
	api, err := c.client.open(ctx)
	if err != nil {
		return err
	}
	defer api.close()
	var user struct {
		Privilege struct {
			Roles struct {
				Set []string `json:"$set"`
			} `json:"roles"`
		} `json:"privilege"`
	}
	if err := api.call(ctx, &user, "auth.me"); err != nil {
		return refused(err)
	}
	for _, role := range controlRoles {
		if !slices.Contains(user.Privilege.Roles.Set, role) {
			return fmt.Errorf("%w: the role %s is missing", nas.ErrUnauthorized, role)
		}
	}
	return nil
}

// Do returns once an app is done. Machines only confirm the request, because
// they take their time to shut down.
func (c *Controller) Do(ctx context.Context, order nas.Order) error {
	if !order.Valid() {
		return nas.RefusedError{Reason: "Unknown action"}
	}
	api, err := c.client.open(ctx)
	if err != nil {
		return err
	}
	defer api.close()
	switch order.Kind {
	case nas.KindContainer:
		err = powerApp(ctx, api, order)
	case nas.KindVM:
		err = powerVM(ctx, api, order)
	default:
		err = powerContainer(ctx, api, order)
	}
	var answer *callError
	if errors.As(err, &answer) {
		return nas.RefusedError{Reason: answer.reason()}
	}
	return err
}

func powerApp(ctx context.Context, api *session, order nas.Order) error {
	// The page of TrueNAS restarts apps in the same way.
	method, known := map[string]string{"start": "app.start", "shutdown": "app.stop", "reboot": "app.redeploy"}[order.Action]
	if !known {
		return nas.RefusedError{Reason: "TrueNAS cannot force an app to stop"}
	}
	return api.run(ctx, 0, method, order.Name)
}

func powerVM(ctx context.Context, api *session, order nas.Order) error {
	id, err := api.find(ctx, "vm.query", order.Name)
	if err != nil {
		if !unknownMethod(err) {
			return err
		}
		return powerContainer(ctx, api, order)
	}
	if id == nil {
		// Version 25 also has virtual machines among its containers.
		return powerContainer(ctx, api, order)
	}
	method := map[string]string{"start": "vm.start", "shutdown": "vm.stop", "reboot": "vm.restart", "stop": "vm.poweroff"}[order.Action]
	return api.run(ctx, machinePatience, method, id)
}

// powerContainer knows the containers of version 25 and those of newer ones.
func powerContainer(ctx context.Context, api *session, order nas.Order) error {
	id, err := api.find(ctx, "virt.instance.query", order.Name)
	if err == nil && id != nil {
		gentle, hard := map[string]any{"timeout": shutdownTime}, map[string]any{"force": true}
		switch order.Action {
		case "start":
			return api.run(ctx, machinePatience, "virt.instance.start", id)
		case "shutdown":
			return api.run(ctx, machinePatience, "virt.instance.stop", id, gentle)
		case "reboot":
			return api.run(ctx, machinePatience, "virt.instance.restart", id, gentle)
		default:
			return api.run(ctx, machinePatience, "virt.instance.stop", id, hard)
		}
	}
	if err != nil && !unknownMethod(err) {
		return err
	}
	id, err = api.find(ctx, "container.query", order.Name)
	if err != nil && !unknownMethod(err) {
		return err
	}
	if err != nil || id == nil {
		return nas.RefusedError{Reason: "There is no machine with this name"}
	}
	switch order.Action {
	case "start":
		return api.run(ctx, machinePatience, "container.start", id)
	case "shutdown":
		return api.run(ctx, machinePatience, "container.stop", id)
	case "reboot":
		if err := api.run(ctx, 0, "container.stop", id); err != nil {
			return err
		}
		return api.run(ctx, machinePatience, "container.start", id)
	default:
		return api.run(ctx, machinePatience, "container.stop", id, map[string]any{"force": true})
	}
}

// find returns the ID that belongs to a name, or nil.
func (s *session) find(ctx context.Context, method, name string) (any, error) {
	var found []struct {
		ID any `json:"id"`
	}
	filter := []any{[]any{"name", "=", name}}
	if err := s.call(ctx, &found, method, filter); err != nil || len(found) == 0 {
		return nil, err
	}
	return found[0].ID, nil
}

// run calls a method and waits for its job, if it is one. With some patience,
// it only waits that long for a refusal.
func (s *session) run(ctx context.Context, patience time.Duration, method string, params ...any) error {
	var answer json.RawMessage
	if err := s.call(ctx, &answer, method, params...); err != nil {
		return err
	}
	var job int
	if json.Unmarshal(answer, &job) != nil || job == 0 {
		return nil
	}
	started := time.Now()
	for {
		var jobs []struct {
			State string `json:"state"`
			Error string `json:"error"`
		}
		if err := s.call(ctx, &jobs, "core.get_jobs", []any{[]any{"id", "=", job}}); err != nil {
			return err
		}
		// A job that is no longer listed has ended.
		if len(jobs) == 0 || jobs[0].State == "SUCCESS" {
			return nil
		}
		if jobs[0].State == "FAILED" || jobs[0].State == "ABORTED" {
			reason, _, _ := strings.Cut(strings.TrimSpace(jobs[0].Error), "\n")
			return nas.RefusedError{Reason: readable(reason)}
		}
		if patience > 0 && time.Since(started) > patience {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(jobEvery):
		}
	}
}

func readable(reason string) string {
	reason = errorCode.ReplaceAllString(reason, "")
	if reason == "" {
		return "TrueNAS refused without a reason"
	}
	return reason
}

// reason is the first line of the answer, without its code.
func (e *callError) reason() string {
	first, _, _ := strings.Cut(strings.TrimSpace(e.Data.Reason), "\n")
	if first == "" {
		first = e.Message
	}
	return readable(first)
}

// methodNotFound is the number of this error in JSON-RPC.
const methodNotFound = -32601

func unknownMethod(err error) bool {
	var answer *callError
	return errors.As(err, &answer) && answer.Code == methodNotFound
}
