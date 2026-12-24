package proxmox

import (
	"context"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// Pool is a ZFS pool.
type Pool struct {
	Name          string `json:"name"`
	Size          Number `json:"size"`
	Allocated     Number `json:"alloc"`
	Fragmentation Number `json:"frag"`
	Health        string `json:"health"`
}

func (c *Client) Pools(ctx context.Context, node string) ([]Pool, error) {
	var pools []Pool
	return pools, c.get(ctx, nodePath(node, "/disks/zfs"), nil, &pools)
}

type Service struct {
	Name        string `json:"service"`
	Description string `json:"desc"`
	State       string `json:"state"`
	ActiveState string `json:"active-state"`
	UnitState   string `json:"unit-state"`
}

// Services lists the services that belong to Proxmox.
func (c *Client) Services(ctx context.Context, node string) ([]Service, error) {
	var services []Service
	return services, c.get(ctx, nodePath(node, "/services"), nil, &services)
}

type Interface struct {
	Name    string `json:"iface"`
	Type    string `json:"type"`
	Active  Number `json:"active"`
	IPv4    string `json:"cidr"`
	IPv6    string `json:"cidr6"`
	Gateway string `json:"gateway"`
	Bridged string `json:"bridge_ports"`
	Bonded  string `json:"slaves"`
	Comment string `json:"comments"`
}

func (c *Client) Interfaces(ctx context.Context, node string) ([]Interface, error) {
	var interfaces []Interface
	return interfaces, c.get(ctx, nodePath(node, "/network"), nil, &interfaces)
}

type Certificate struct {
	File        string `json:"filename"`
	Issuer      string `json:"issuer"`
	ExpiresAt   Number `json:"notafter"`
	Fingerprint string `json:"fingerprint"`
}

func (c *Client) Certificates(ctx context.Context, node string) ([]Certificate, error) {
	var certificates []Certificate
	return certificates, c.get(ctx, nodePath(node, "/certificates/info"), nil, &certificates)
}

type Device struct {
	ID     string `json:"id"`
	Class  string `json:"class"`
	Name   string `json:"device_name"`
	Vendor string `json:"vendor_name"`
}

// Devices lists the PCI devices without bridges and other parts of the chipset.
func (c *Client) Devices(ctx context.Context, node string) ([]Device, error) {
	var devices []Device
	return devices, c.get(ctx, nodePath(node, "/hardware/pci"), nil, &devices)
}

func (c *Client) NameServers(ctx context.Context, node string) ([]string, error) {
	var answer struct {
		First  string `json:"dns1"`
		Second string `json:"dns2"`
		Third  string `json:"dns3"`
	}
	if err := c.get(ctx, nodePath(node, "/dns"), nil, &answer); err != nil {
		return nil, err
	}
	return slices.DeleteFunc([]string{answer.First, answer.Second, answer.Third}, func(address string) bool { return address == "" }), nil
}

func (c *Client) TimeZone(ctx context.Context, node string) (string, error) {
	var answer struct {
		Name string `json:"timezone"`
	}
	return answer.Name, c.get(ctx, nodePath(node, "/time"), nil, &answer)
}

// Journal returns the last lines of the system log. It needs the privilege
// Sys.Syslog, which the role PVEAuditor does not contain.
func (c *Client) Journal(ctx context.Context, node string, count int) ([]string, error) {
	var lines []string
	if err := c.get(ctx, nodePath(node, "/journal"), url.Values{"lastentries": {strconv.Itoa(count)}}, &lines); err != nil {
		return nil, err
	}
	// The first and the last line are positions for reading on.
	return slices.DeleteFunc(lines, func(line string) bool { return strings.HasPrefix(line, "s=") }), nil
}
