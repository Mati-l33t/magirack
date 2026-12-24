package proxmox

import (
	"context"
	"fmt"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

const taskLogLines = 20_000

func nodePath(node, rest string) string {
	return "/nodes/" + url.PathEscape(node) + rest
}

func guestPath(node, kind string, id int, rest string) string {
	return nodePath(node, fmt.Sprintf("/%s/%d%s", kind, id, rest))
}

func (c *Client) Resources(ctx context.Context) ([]Resource, error) {
	var resources []Resource
	return resources, c.get(ctx, "/cluster/resources", nil, &resources)
}

func (c *Client) NodeStatus(ctx context.Context, node string) (NodeStatus, error) {
	var status NodeStatus
	return status, c.get(ctx, nodePath(node, "/status"), nil, &status)
}

func (c *Client) Disks(ctx context.Context, node string) ([]Disk, error) {
	var disks []Disk
	return disks, c.get(ctx, nodePath(node, "/disks/list"), nil, &disks)
}

func (c *Client) Updates(ctx context.Context, node string) ([]Update, error) {
	updates := []Update{}
	return updates, c.get(ctx, nodePath(node, "/apt/update"), nil, &updates)
}

// Tasks lists tasks from the newest to the oldest, including running ones.
func (c *Client) Tasks(ctx context.Context, node string, filter url.Values) ([]Task, error) {
	query := url.Values{"source": {"all"}}
	for key, values := range filter {
		query[key] = values
	}
	var tasks []Task
	return tasks, c.get(ctx, nodePath(node, "/tasks"), query, &tasks)
}

func (c *Client) TaskLog(ctx context.Context, node, id string) ([]string, error) {
	var lines []struct {
		Text string `json:"t"`
	}
	query := url.Values{"limit": {strconv.Itoa(taskLogLines)}}
	if err := c.get(ctx, nodePath(node, "/tasks/"+url.PathEscape(id)+"/log"), query, &lines); err != nil {
		return nil, err
	}
	text := make([]string, len(lines))
	for index, line := range lines {
		text[index] = line.Text
	}
	return text, nil
}

// NodeHistory returns the stored history for "hour", "day", "week", "month" or "year".
func (c *Client) NodeHistory(ctx context.Context, node, timeframe string) ([]Point, error) {
	return c.history(ctx, nodePath(node, "/rrddata"), timeframe)
}

func (c *Client) GuestHistory(ctx context.Context, node, kind string, id int, timeframe string) ([]Point, error) {
	return c.history(ctx, guestPath(node, kind, id, "/rrddata"), timeframe)
}

func (c *Client) history(ctx context.Context, path, timeframe string) ([]Point, error) {
	var points []Point
	return points, c.get(ctx, path, url.Values{"timeframe": {timeframe}, "cf": {"AVERAGE"}}, &points)
}

func (c *Client) GuestConfig(ctx context.Context, node, kind string, id int) (GuestConfig, error) {
	var config GuestConfig
	return config, c.get(ctx, guestPath(node, kind, id, "/config"), nil, &config)
}

// Snapshots leaves out the entry that stands for the current state.
func (c *Client) Snapshots(ctx context.Context, node, kind string, id int) ([]Snapshot, error) {
	var entries []Snapshot
	if err := c.get(ctx, guestPath(node, kind, id, "/snapshot"), nil, &entries); err != nil {
		return nil, err
	}
	snapshots := []Snapshot{}
	for _, entry := range entries {
		if entry.Name != "current" {
			snapshots = append(snapshots, entry)
		}
	}
	return snapshots, nil
}

// ContainerAddress returns the first usable address of a running container,
// preferring IPv4, or an empty string.
func (c *Client) ContainerAddress(ctx context.Context, node string, id int) (string, error) {
	var interfaces []struct {
		Name string `json:"name"`
		IPv4 string `json:"inet"`
		IPv6 string `json:"inet6"`
	}
	if err := c.get(ctx, guestPath(node, KindLXC, id, "/interfaces"), nil, &interfaces); err != nil {
		return "", err
	}
	fallback := ""
	for _, entry := range interfaces {
		if entry.Name == "lo" || strings.HasPrefix(entry.Name, "docker") || strings.HasPrefix(entry.Name, "br-") {
			continue
		}
		if prefix, err := netip.ParsePrefix(entry.IPv4); err == nil {
			return prefix.Addr().String(), nil
		}
		if prefix, err := netip.ParsePrefix(entry.IPv6); err == nil && fallback == "" && !prefix.Addr().IsLinkLocalUnicast() {
			fallback = prefix.Addr().String()
		}
	}
	return fallback, nil
}

func (c *Client) BackupJobs(ctx context.Context) ([]BackupJob, error) {
	var jobs []BackupJob
	return jobs, c.get(ctx, "/cluster/backup", nil, &jobs)
}

// GuestsWithoutBackup returns the guests that no backup job covers.
func (c *Client) GuestsWithoutBackup(ctx context.Context) ([]int, error) {
	var guests []struct {
		ID int `json:"vmid"`
	}
	if err := c.get(ctx, "/cluster/backup-info/not-backed-up", nil, &guests); err != nil {
		return nil, err
	}
	ids := make([]int, len(guests))
	for index, guest := range guests {
		ids[index] = guest.ID
	}
	return ids, nil
}
