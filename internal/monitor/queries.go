package monitor

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/Mati-l33t/magirack/internal/proxmox"
)

const guestTasks = 50

var (
	ErrUnknownGuest = errors.New("there is no guest with this ID")
	ErrUnknownRange = errors.New("unknown time range")
)

// ranges are the periods for which Proxmox keeps history.
var ranges = []string{"hour", "day", "week", "month", "year"}

var taskLabels = map[string]string{
	"qmstart": "Start", "vzstart": "Start",
	"qmshutdown": "Shut down", "vzshutdown": "Shut down",
	"qmreboot": "Restart", "vzreboot": "Restart",
	"qmstop": "Force stop", "vzstop": "Force stop",
	"qmreset": "Reset", "qmsuspend": "Pause", "vzsuspend": "Pause",
	"qmresume": "Resume", "vzresume": "Resume",
	"vzdump":   "Backup",
	"qmcreate": "Create", "vzcreate": "Create",
	"qmrestore": "Restore", "vzrestore": "Restore",
	"qmdestroy": "Delete", "vzdestroy": "Delete",
	"qmclone": "Clone", "vzclone": "Clone",
	"qmconfig": "Change settings", "resize": "Resize disk",
	"qmmove": "Move disk", "move_volume": "Move disk",
	"qmigrate": "Move to another host", "vzmigrate": "Move to another host",
	"qmtemplate": "Make template", "vztemplate": "Make template",
	"qmsnapshot": "Snapshot", "vzsnapshot": "Snapshot",
	"qmdelsnapshot": "Delete snapshot", "vzdelsnapshot": "Delete snapshot",
	"qmrollback": "Restore snapshot", "vzrollback": "Restore snapshot",
	"vncproxy": "Console", "termproxy": "Console", "spiceproxy": "Console", "vncshell": "Console",
	"startall": "Start all", "stopall": "Shut down all", "suspendall": "Pause all", "migrateall": "Move all to another host",
	"srvstart": "Start service", "srvstop": "Stop service", "srvrestart": "Restart service", "srvreload": "Reload service",
	"aptupdate": "Look for updates", "download": "Download file", "imgcopy": "Upload file", "imgdel": "Delete file",
	"zfscreate": "Create ZFS pool", "zfsremove": "Delete ZFS pool", "lvmcreate": "Create LVM", "lvmthincreate": "Create LVM-thin",
	"acmenewcert": "Order certificate", "acmerenew": "Renew certificate", "auth-realm-sync": "Update users",
	"vzupdate": "Look for templates", "prunebackups": "Delete old backups",
	"hastart": "Start by cluster", "hastop": "Stop by cluster", "hamigrate": "Move by cluster",
}

// LocateGuest returns what is needed to address a guest in Proxmox. In a
// cluster it finds the server on which the guest is now.
func (m *Monitor) LocateGuest(id int) (node, kind string, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	answered := false
	for _, name := range m.order {
		current := m.nodes[name]
		answered = answered || current.seen
		for _, guest := range current.host.Guests {
			if guest.ID != id {
				continue
			}
			if guest.Kind == "vm" {
				return name, proxmox.KindVM, nil
			}
			return name, proxmox.KindLXC, nil
		}
	}
	if !answered {
		return "", "", ErrNotReady
	}
	return "", "", ErrUnknownGuest
}

// HasScreen is false for a guest that has only a text console.
func (m *Monitor) HasScreen(ctx context.Context, node, kind string, id int) (bool, error) {
	if kind != proxmox.KindVM {
		return false, nil
	}
	config, err := m.api().GuestConfig(ctx, node, kind, id)
	return config.HasScreen(), err
}

// HostHistory returns the stored history of the host.
func (m *Monitor) HostHistory(ctx context.Context, node, timeframe string) ([]Point, error) {
	if !slices.Contains(ranges, timeframe) {
		return nil, ErrUnknownRange
	}
	history, err := m.api().NodeHistory(ctx, node, timeframe)
	return points(history), err
}

func (m *Monitor) GuestHistory(ctx context.Context, id int, timeframe string) ([]Point, error) {
	if !slices.Contains(ranges, timeframe) {
		return nil, ErrUnknownRange
	}
	node, kind, err := m.LocateGuest(id)
	if err != nil {
		return nil, err
	}
	history, err := m.api().GuestHistory(ctx, node, kind, id, timeframe)
	return points(history), err
}

// points keeps gaps as nil, so the browser can show them as gaps.
func points(history []proxmox.Point) []Point {
	list := make([]Point, len(history))
	for index, entry := range history {
		memory := entry.MemoryUsed
		if !memory.Valid {
			memory = entry.Memory
		}
		list[index] = Point{
			Time:       entry.Time.Value,
			CPU:        entry.CPU.Pointer(),
			MemoryUsed: memory.Pointer(),
			Received:   rate(entry.NetworkIn),
			Sent:       rate(entry.NetworkOut),
		}
	}
	return list
}

func rate(bytesPerSecond proxmox.Number) *float64 {
	if !bytesPerSecond.Valid {
		return nil
	}
	value := megabits(bytesPerSecond.Value)
	return &value
}

func (m *Monitor) GuestDetails(ctx context.Context, id int) (GuestDetails, error) {
	node, kind, err := m.LocateGuest(id)
	if err != nil {
		return GuestDetails{}, err
	}
	config, err := m.api().GuestConfig(ctx, node, kind, id)
	if err != nil {
		return GuestDetails{}, err
	}
	found, err := m.api().Snapshots(ctx, node, kind, id)
	if err != nil {
		return GuestDetails{}, err
	}
	snapshots := make([]Snapshot, len(found))
	for index, snapshot := range found {
		snapshots[index] = Snapshot{Name: snapshot.Name, CreatedAt: snapshot.CreatedAt.Pointer()}
	}
	return GuestDetails{StartsWithHost: config.StartAtBoot.Value == 1, Snapshots: snapshots}, nil
}

// GuestTasks lists the tasks of one guest, the newest first. Backup jobs that
// cover several guests are not linked to a guest by Proxmox, so their results are added.
func (m *Monitor) GuestTasks(ctx context.Context, id int) ([]Task, error) {
	home, _, err := m.LocateGuest(id)
	if err != nil {
		return nil, err
	}
	found, err := m.guestTasksOn(ctx, home, id)
	if err != nil {
		return nil, err
	}
	// The guest may have been on another server of the cluster before.
	others := m.hosts()
	earlier := make([][]proxmox.Task, len(others))
	var group sync.WaitGroup
	for index, state := range others {
		if state.Name != home && state.Problem == nil {
			group.Go(func() { earlier[index], _ = m.guestTasksOn(ctx, state.Name, id) })
		}
	}
	group.Wait()
	found = append(found, slices.Concat(earlier...)...)

	tasks := []Task{}
	listed := map[string]bool{}
	for _, entry := range found {
		listed[entry.ID] = true
		tasks = append(tasks, task(entry))
	}
	for _, result := range m.backupsOf(id) {
		if listed[result.TaskID] {
			continue
		}
		status := "ok"
		if !result.OK {
			status = "failed"
		}
		tasks = append(tasks, Task{
			ID: result.TaskID, Label: taskLabels["vzdump"], StartedAt: result.StartedAt,
			Duration: result.Duration, User: "a backup job", Status: status,
		})
	}
	slices.SortStableFunc(tasks, func(a, b Task) int { return int(b.StartedAt - a.StartedAt) })
	return tasks, nil
}

func (m *Monitor) guestTasksOn(ctx context.Context, node string, id int) ([]proxmox.Task, error) {
	return m.api().Tasks(ctx, node, url.Values{
		"vmid":  {strconv.Itoa(id)},
		"limit": {strconv.Itoa(guestTasks)},
	})
}

func task(entry proxmox.Task) Task {
	label, ok := taskLabels[entry.Type]
	if !ok {
		label = entry.Type
	}
	result := Task{ID: entry.ID, Label: label, StartedAt: entry.StartedAt.Value, User: entry.User, Status: "running"}
	if entry.EndedAt.Valid {
		duration := entry.EndedAt.Value - entry.StartedAt.Value
		result.Duration = &duration
		switch {
		case entry.Status == "OK":
			result.Status = "ok"
		case strings.HasPrefix(entry.Status, "WARNINGS"):
			result.Status = "warning"
		default:
			result.Status = "failed"
		}
	}
	return result
}

func (m *Monitor) backupsOf(id int) []BackupResult {
	m.mu.Lock()
	defer m.mu.Unlock()
	var results []BackupResult
	for _, current := range m.nodes {
		for _, task := range current.details.backupTasks {
			if result, ok := task.results[id]; ok {
				results = append(results, result)
			}
		}
	}
	return results
}

// TaskLog returns the output of a task. For a backup of several guests, only
// the part about the given guest is returned.
func (m *Monitor) TaskLog(ctx context.Context, taskID string, guest int) ([]string, error) {
	// The ID starts with the name of the server that did the work.
	node := strings.Split(taskID, ":")[1]
	if err := m.ready(node); err != nil {
		return nil, err
	}
	lines, err := m.api().TaskLog(ctx, node, taskID)
	if err != nil {
		return nil, err
	}
	sections := splitBackupLog(lines)
	if len(sections) > 1 {
		for _, section := range sections {
			if section.guest == guest {
				return lines[section.from:section.to], nil
			}
		}
	}
	return lines, nil
}

func (m *Monitor) Backups(node string) (*Backups, error) {
	for _, state := range m.hosts() {
		if state.Name == node && state.backups != nil {
			return state.backups, nil
		}
	}
	return nil, ErrNotReady
}

func (m *Monitor) Updates(node string) ([]Update, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if current := m.nodes[node]; current != nil && current.details.updates != nil {
		return current.details.updates, nil
	}
	return nil, ErrNotReady
}
