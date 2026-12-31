package monitor

import (
	"context"
	"errors"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Mati-l33t/magirack/internal/proxmox"
)

const (
	detailsTick   = 5 * time.Second
	detailsRetry  = time.Minute
	backupHistory = 35 * 24 * time.Hour
	backupTasks   = 200
	// A running backup is looked at in every round, so this is a little less than detailsTick.
	backupWatch = 4 * time.Second
	// firstLook gives Proxmox the time to begin.
	firstLook = 3 * time.Second
)

// details change slowly and are refreshed on their own schedule. The slices
// and maps are replaced, never modified, so copies stay valid.
type details struct {
	disks []Disk
	pools []Pool
	// failedServices are the names of services that stopped with an error.
	failedServices []string
	// startsWithHost tells about stopped guests whether they should run.
	startsWithHost map[int]bool
	updates        []Update
	plan           *backupPlan
	// backupTasks are the backups of the last weeks by the ID of their task.
	backupTasks map[string]backupTask
	// backupsAt is when to look at the backups again, before their usual time. It is zero
	// while no backup runs.
	backupsAt time.Time
	// identity and fingerprint belong to the certificates of the server.
	identity, fingerprint string
}

// backupPlan tells which backups are meant to happen.
type backupPlan struct {
	jobs []BackupJob
	// uncovered are the guests without a job.
	uncovered []int
}

type backupTask struct {
	// ended is false when more results may follow.
	ended   bool
	results map[int]BackupResult
	// saving is the guest that a running task is for. It is zero for a job with several
	// guests, because nobody follows its log that closely.
	saving int
	// waiting, startedAt and progress tell how far that is.
	waiting   bool
	startedAt float64
	progress  *float64
	// orderedAt is set for a backup that MagiRack has just started, until Proxmox lists it.
	orderedAt time.Time
}

type chore struct {
	name  string
	every time.Duration
	run   func(ctx context.Context, host Host) error
	// early tells when to run it before its time. It can be nil.
	early func(host Host) bool
	due   time.Time
	last  string
}

func (m *Monitor) chores() []*chore {
	return []*chore{
		{name: "addresses", every: 2 * time.Minute, run: m.refreshAddresses},
		{name: "stopped guests", every: time.Minute, run: m.refreshStopped},
		{name: "certificates", every: time.Hour, run: m.refreshIdentity},
		{name: "backups", every: 5 * time.Minute, run: m.refreshBackups, early: m.expectsBackup},
		{name: "services", every: 10 * time.Minute, run: m.refreshServices},
		{name: "ZFS pools", every: 5 * time.Minute, run: m.refreshPools},
		{name: "updates", every: time.Hour, run: m.refreshUpdates},
		// Reading the disk health can wake sleeping disks, so it is done rarely.
		{name: "disks", every: 6 * time.Hour, run: m.refreshDisks},
	}
}

func (m *Monitor) refreshDetails() {
	ticker := time.NewTicker(detailsTick)
	defer ticker.Stop()
	for {
		var group sync.WaitGroup
		for _, state := range m.hosts() {
			if state.Problem != nil {
				continue
			}
			m.mu.Lock()
			current := m.nodes[state.Name]
			m.mu.Unlock()
			if current != nil {
				group.Go(func() { m.perform(current.chores, state.Host) })
			}
		}
		group.Wait()
		select {
		case <-m.ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// perform does what is due on one server.
func (m *Monitor) perform(chores []*chore, host Host) {
	for _, chore := range chores {
		early := chore.early != nil && chore.early(host)
		if !early && time.Now().Before(chore.due) || m.ctx.Err() != nil {
			continue
		}
		err := chore.run(m.ctx, host)
		chore.due = time.Now().Add(chore.every)
		if err == nil {
			chore.last = ""
			continue
		}
		if !errors.Is(err, proxmox.ErrForbidden) {
			chore.due = time.Now().Add(detailsRetry)
		}
		if err.Error() != chore.last && m.ctx.Err() == nil {
			chore.last = err.Error()
			m.log.Warn("could not refresh "+chore.name, "name", host.Name, "error", err)
		}
	}
}

// change does nothing when the server has left the cluster in the meantime.
func (m *Monitor) change(host Host, change func(*details)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if current := m.nodes[host.Name]; current != nil {
		change(&current.details)
	}
}

func (m *Monitor) refreshAddresses(ctx context.Context, host Host) error {
	var problems []error
	found := map[int]string{}
	for _, guest := range host.Guests {
		if guest.Kind != "lxc" || !guest.Running {
			found[guest.ID] = ""
			continue
		}
		address, err := m.api().ContainerAddress(ctx, host.Name, guest.ID)
		if err != nil {
			problems = append(problems, err)
			continue
		}
		found[guest.ID] = address
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	maps.Copy(m.addresses, found)
	return errors.Join(problems...)
}

// refreshStopped finds out which of the stopped guests should run. Most guests
// run, so this takes few requests.
func (m *Monitor) refreshStopped(ctx context.Context, host Host) error {
	starts := map[int]bool{}
	for _, guest := range host.Guests {
		if guest.Running {
			continue
		}
		kind := proxmox.KindLXC
		if guest.Kind == "vm" {
			kind = proxmox.KindVM
		}
		config, err := m.api().GuestConfig(ctx, host.Name, kind, guest.ID)
		if err != nil {
			return err
		}
		starts[guest.ID] = config.StartAtBoot.Value == 1
	}
	m.change(host, func(d *details) { d.startsWithHost = starts })
	return nil
}

func (m *Monitor) refreshIdentity(ctx context.Context, host Host) error {
	identity, fingerprint, err := m.api().Identify(ctx, host.Name)
	if err != nil {
		return err
	}
	m.change(host, func(d *details) { d.identity, d.fingerprint = identity, fingerprint })
	m.saveMembers()
	return nil
}

func (m *Monitor) refreshUpdates(ctx context.Context, host Host) error {
	available, err := m.api().Updates(ctx, host.Name)
	if err != nil {
		return err
	}
	updates := make([]Update, len(available))
	for index, entry := range available {
		updates[index] = Update(entry)
	}
	slices.SortFunc(updates, func(a, b Update) int { return strings.Compare(a.Package, b.Package) })
	m.change(host, func(d *details) { d.updates = updates })
	return nil
}

func (m *Monitor) refreshDisks(ctx context.Context, host Host) error {
	found, err := m.api().Disks(ctx, host.Name)
	if err != nil {
		return err
	}
	disks := make([]Disk, len(found))
	for index, entry := range found {
		disks[index] = Disk{
			ID:       strings.TrimPrefix(entry.Path, "/dev/"),
			Model:    entry.Model,
			Serial:   entry.Serial,
			Kind:     diskKind(entry.Type),
			Use:      entry.Used,
			Capacity: entry.Size.Value,
			Health:   diskHealth(entry),
		}
		if entry.LifeLeft.Valid && entry.Type != "hdd" {
			left := entry.LifeLeft.Value / 100
			disks[index].LifeLeft = &left
		}
	}
	slices.SortFunc(disks, func(a, b Disk) int { return strings.Compare(a.ID, b.ID) })
	m.change(host, func(d *details) { d.disks = disks })
	return nil
}

func diskKind(kind string) string {
	switch kind {
	case "ssd", "hdd", "nvme":
		return kind
	default:
		return ""
	}
}

func diskHealth(disk proxmox.Disk) Health {
	switch strings.ToUpper(disk.Health) {
	case "PASSED", "OK":
		return HealthOK
	case "", "UNKNOWN":
		return HealthUnknown
	default:
		return HealthFailed
	}
}

func (m *Monitor) refreshBackups(ctx context.Context, host Host) error {
	started := time.Now()
	// When something goes wrong, the next try is not early.
	m.change(host, func(d *details) { d.backupsAt = time.Time{} })
	client := m.api()
	jobs, err := client.BackupJobs(ctx)
	if err != nil {
		return err
	}
	uncovered, err := client.GuestsWithoutBackup(ctx)
	if err != nil {
		return err
	}
	tasks, err := client.Tasks(ctx, host.Name, url.Values{
		"typefilter": {"vzdump"},
		"since":      {strconv.FormatInt(time.Now().Add(-backupHistory).Unix(), 10)},
		"limit":      {strconv.Itoa(backupTasks)},
	})
	if err != nil {
		return err
	}

	var known map[string]backupTask
	m.change(host, func(d *details) { known = d.backupTasks })
	found := map[string]backupTask{}
	for _, task := range tasks {
		entry := known[task.ID]
		if !entry.ended {
			lines, err := client.TaskLog(ctx, host.Name, task.ID)
			if err != nil {
				return err
			}
			before := entry
			entry = readBackupTask(task, lines)
			// The log does not tell how long it waited, so the time counts from the last look.
			if entry.waiting {
				entry.startedAt = float64(started.Unix())
			} else if before.startedAt > entry.startedAt {
				entry.startedAt = before.startedAt
			}
		}
		found[task.ID] = entry
	}
	m.change(host, func(d *details) {
		watch := backupWatch
		for id, task := range d.backupTasks {
			if _, listed := found[id]; !listed && task.orderedAt.After(started) {
				found[id], watch = task, firstLook
			}
		}
		d.plan, d.backupTasks = &backupPlan{backupJobs(jobs, host.Name), uncovered}, found
		for _, task := range found {
			if !task.ended && task.saving != 0 {
				d.backupsAt = time.Now().Add(watch)
			}
		}
	})
	return nil
}

// expectsBackup tells whether a running backup should be looked at again.
func (m *Monitor) expectsBackup(host Host) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	current := m.nodes[host.Name]
	return current != nil && !current.details.backupsAt.IsZero() && time.Now().After(current.details.backupsAt)
}

// FollowBackup remembers a backup that was just started, before Proxmox lists it.
func (m *Monitor) FollowBackup(node string, guest int, task string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	current := m.nodes[node]
	if current == nil {
		return
	}
	tasks := maps.Clone(current.details.backupTasks)
	if tasks == nil {
		tasks = map[string]backupTask{}
	}
	now := time.Now()
	tasks[task] = backupTask{saving: guest, startedAt: float64(now.Unix()), orderedAt: now}
	current.details.backupTasks, current.details.backupsAt = tasks, now.Add(firstLook)
}

// Saving tells whether a backup of the guest is running.
func (m *Monitor) Saving(guest int) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.runningBackup(guest) != nil
}

// runningBackup needs the lock to be held. It returns nil while no backup is made of the guest.
func (m *Monitor) runningBackup(guest int) *RunningBackup {
	var running *RunningBackup
	var last BackupResult
	for _, current := range m.nodes {
		for id, task := range current.details.backupTasks {
			if !task.ended && task.saving == guest {
				running = &RunningBackup{TaskID: id, Waiting: task.waiting, StartedAt: task.startedAt, Progress: task.progress}
			}
			if result, found := task.results[guest]; found && result.OK && result.StartedAt > last.StartedAt {
				last = result
			}
		}
	}
	if running != nil {
		running.Usual = last.Duration
	}
	return running
}

// backups needs the lock to be held. It returns nil until the server has told
// about its backups. A guest may have been saved on another server of the
// cluster before it moved, so all of them are searched.
func (m *Monitor) backups(host Host) *Backups {
	plan := m.nodes[host.Name].details.plan
	if plan == nil {
		return nil
	}
	last, success := map[int]BackupResult{}, map[int]BackupResult{}
	for _, current := range m.nodes {
		for _, task := range current.details.backupTasks {
			for id, result := range task.results {
				if known, found := last[id]; !found || known.StartedAt < result.StartedAt {
					last[id] = result
				}
				if known, found := success[id]; result.OK && (!found || known.StartedAt < result.StartedAt) {
					success[id] = result
				}
			}
		}
	}
	guests := make([]GuestBackup, len(host.Guests))
	for index, guest := range host.Guests {
		guests[index] = GuestBackup{
			Key: guest.Key, ID: guest.ID, Name: guest.Name, Kind: guest.Kind, Scheduled: !slices.Contains(plan.uncovered, guest.ID),
		}
		if result, found := last[guest.ID]; found {
			guests[index].Last = &result
		}
		if result, found := success[guest.ID]; found {
			guests[index].LastSuccess = &result
		}
	}
	return &Backups{Jobs: plan.jobs, Guests: guests}
}

func backupJobs(jobs []proxmox.BackupJob, node string) []BackupJob {
	list := []BackupJob{}
	for _, job := range jobs {
		if job.Node != "" && job.Node != node {
			continue
		}
		list = append(list, BackupJob{
			ID:       job.ID,
			Comment:  job.Comment,
			Schedule: job.Schedule,
			Storage:  job.Storage,
			Enabled:  !job.Enabled.Valid || job.Enabled.Value == 1,
			NextRun:  job.NextRun.Pointer(),
		})
	}
	return list
}
