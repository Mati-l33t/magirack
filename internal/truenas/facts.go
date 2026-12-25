package truenas

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/Mati-l33t/magirack/internal/nas"
)

const (
	appsEvery    = 15 * time.Second
	storageEvery = time.Minute
	// TrueNAS itself does not ask the disks more often.
	temperaturesEvery = 5 * time.Minute
	// TrueNAS asks its makers for this.
	updatesEvery  = time.Hour
	activityEvery = 10 * time.Second
)

// The types below have only the fields that are needed. Texts and numbers that
// TrueNAS does not know arrive as null and stay empty.

type system struct {
	Version      string  `json:"version"`
	Hostname     string  `json:"hostname"`
	Processor    string  `json:"model"`
	Cores        int     `json:"cores"`
	Uptime       float64 `json:"uptime_seconds"`
	Started      date    `json:"boottime"`
	Manufacturer string  `json:"system_manufacturer"`
	Product      string  `json:"system_product"`
	// Memory is in bytes.
	Memory float64 `json:"physmem"`
}

type reboot struct {
	Reasons []struct {
		Code string `json:"code"`
	} `json:"reboot_required_reasons"`
}

type update struct {
	Status *struct {
		New *struct {
			Version string `json:"version"`
		} `json:"new_version"`
	} `json:"status"`
}

type service struct {
	Service string `json:"service"`
	Enabled bool   `json:"enable"`
	State   string `json:"state"`
}

type networkCard struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

type disk struct {
	Name   string  `json:"name"`
	Model  string  `json:"model"`
	Serial string  `json:"serial"`
	Size   float64 `json:"size"`
	Type   string  `json:"type"`
	Pool   string  `json:"pool"`
}

// date is how TrueNAS writes a time.
type date struct {
	Milliseconds int64 `json:"$date"`
}

type alert struct {
	ID        string         `json:"uuid"`
	Time      date           `json:"datetime"`
	Level     string         `json:"level"`
	Text      string         `json:"formatted"`
	Class     string         `json:"klass"`
	Args      map[string]any `json:"args"`
	Dismissed bool           `json:"dismissed"`
}

type pool struct {
	Name      string            `json:"name"`
	Status    string            `json:"status"`
	Healthy   bool              `json:"healthy"`
	Size      float64           `json:"size"`
	Allocated float64           `json:"allocated"`
	Scan      *scan             `json:"scan"`
	Topology  map[string][]vdev `json:"topology"`
}

type scan struct {
	Function   string   `json:"function"`
	State      string   `json:"state"`
	Percentage *float64 `json:"percentage"`
}

// vdev is a disk, or a group of disks that belong together.
type vdev struct {
	Type   string `json:"type"`
	Status string `json:"status"`
	Disk   string `json:"disk"`
	Stats  struct {
		Read     float64 `json:"read_errors"`
		Write    float64 `json:"write_errors"`
		Checksum float64 `json:"checksum_errors"`
	} `json:"stats"`
	Children []vdev `json:"children"`
}

type property struct {
	Parsed float64 `json:"parsed"`
}

type dataset struct {
	ID        string   `json:"id"`
	Used      property `json:"used"`
	Available property `json:"available"`
}

type app struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	State   string `json:"state"`
	Upgrade bool   `json:"upgrade_available"`
	Latest  string `json:"latest_version"`
	Images  bool   `json:"image_updates_available"`
	// Custom apps come from the owner and not from the catalog.
	Custom  bool   `json:"custom_app"`
	Version string `json:"human_version"`
	// Metadata has the version of the program itself.
	Metadata struct {
		AppVersion string `json:"app_version"`
	} `json:"metadata"`
	Workloads struct {
		Ports []struct {
			Protocol string `json:"protocol"`
			Host     []struct {
				Port int `json:"host_port"`
			} `json:"host_ports"`
		} `json:"used_ports"`
		Containers []workload `json:"container_details"`
	} `json:"active_workloads"`
	Portals map[string]string `json:"portals"`
}

type machine struct {
	Name    string `json:"name"`
	Sockets int    `json:"vcpus"`
	Cores   int    `json:"cores"`
	Threads int    `json:"threads"`
	// Memory is in MiB.
	Memory float64 `json:"memory"`
	Status struct {
		State string `json:"state"`
	} `json:"status"`
}

type instance struct {
	Name string `json:"name"`
	// Type is CONTAINER or VM.
	Type   string `json:"type"`
	Status string `json:"status"`
	// CPU is the number of cores or a list of them such as "0-3". Without a limit it is nil, like the memory.
	CPU *string `json:"cpu"`
	// Memory is in bytes.
	Memory *float64 `json:"memory"`
}

type appLoad struct {
	Name string `json:"app_name"`
	// CPU is a percentage.
	CPU    float64 `json:"cpu_usage"`
	Memory float64 `json:"memory"`
}

// live is what TrueNAS sends every two seconds.
type live struct {
	CPU map[string]struct {
		Usage       *float64 `json:"usage"`
		Temperature *float64 `json:"temp"`
	} `json:"cpu"`
	Memory struct {
		Cache     float64 `json:"arc_size"`
		Total     float64 `json:"physical_memory_total"`
		Available float64 `json:"physical_memory_available"`
	} `json:"memory"`
	Cards map[string]struct {
		Received float64 `json:"received_bytes_rate"`
		Sent     float64 `json:"sent_bytes_rate"`
	} `json:"interfaces"`
}

// facts are the values that do not change all the time.
type facts struct {
	mu           sync.Mutex
	system       system
	asked        time.Time
	reboot       reboot
	update       update
	services     []service
	cards        []networkCard
	disks        []disk
	temperatures map[string]*float64
	alerts       []alert
	boot         *pool
	pools        []pool
	datasets     []dataset
	apps         []app
	load         map[string]appLoad
	machines     []machine
	containers   []machine
	// instances are what version 25 has in place of containers.
	instances []instance
	activity  activity
	// These say that a part is out of date.
	appsChanged, storageChanged chan struct{}
}

// newFacts needs the user who asks.
func newFacts(user string) *facts {
	return &facts{
		appsChanged: make(chan struct{}, 1), storageChanged: make(chan struct{}, 1),
		activity: activity{reader: user, alerts: map[string]bool{}},
	}
}

// signal does not wait, because one signal is as good as many.
func signal(changed chan struct{}) {
	select {
	case changed <- struct{}{}:
	default:
	}
}

// start asks for what has to be there from the beginning.
func (f *facts) start(ctx context.Context, api *session) error {
	if err := f.askSystem(ctx, api); err != nil {
		// Without the right to read this, there is nothing to show.
		return refused(err)
	}
	return errors.Join(gone(f.askStorage(ctx, api)), gone(f.askApps(ctx, api)))
}

// refresh keeps the values up to date until the context or the connection ends.
// TrueNAS only works on a few calls at once, so they take turns.
func (f *facts) refresh(ctx context.Context, api *session) {
	type task struct {
		ask   func(context.Context, *session) error
		every time.Duration
		due   time.Time
	}
	now := time.Now()
	apps := &task{f.askApps, appsEvery, now.Add(appsEvery)}
	storage := &task{f.askStorage, storageEvery, now.Add(storageEvery)}
	tasks := []*task{
		{f.askSystem, storageEvery, now.Add(storageEvery)},
		storage,
		apps,
		{f.askActivity, activityEvery, now},
		{f.askTemperatures, temperaturesEvery, now},
		{f.askUpdate, updatesEvery, now},
	}
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		for _, task := range tasks {
			if time.Now().Before(task.due) {
				continue
			}
			if gone(task.ask(ctx, api)) != nil {
				return
			}
			task.due = time.Now().Add(task.every)
		}
		select {
		case <-ctx.Done():
			return
		case <-api.ended:
			return
		// The tick is the pause between two looks when a lot changes.
		case <-tick.C:
			select {
			case <-f.appsChanged:
				apps.due = time.Now()
			default:
			}
			select {
			case <-f.storageChanged:
				storage.due = time.Now()
			default:
			}
		}
	}
}

// gone keeps only errors of the connection. A method that is missing in this
// version, or not allowed, must not hide the rest.
func gone(err error) error {
	if errors.Is(err, nas.ErrUnreachable) {
		return err
	}
	return nil
}

// ask calls a method and saves the answer. What was known before stays when it fails.
func ask[T any](ctx context.Context, f *facts, api *session, target *T, method string, params ...any) error {
	var answer T
	if err := api.call(ctx, &answer, method, params...); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	*target = answer
	return nil
}

func (f *facts) askSystem(ctx context.Context, api *session) error {
	if err := ask(ctx, f, api, &f.system, "system.info"); err != nil {
		return err
	}
	f.mu.Lock()
	f.asked = time.Now()
	f.mu.Unlock()
	return errors.Join(
		gone(ask(ctx, f, api, &f.reboot, "system.reboot.info")),
		gone(ask(ctx, f, api, &f.services, "service.query")),
		gone(ask(ctx, f, api, &f.cards, "interface.query")),
	)
}

func (f *facts) askStorage(ctx context.Context, api *session) error {
	err := errors.Join(
		gone(ask(ctx, f, api, &f.disks, "disk.query", []any{}, map[string]any{"extra": map[string]any{"pools": true}})),
		gone(ask(ctx, f, api, &f.alerts, "alert.list")),
		gone(ask(ctx, f, api, &f.boot, "boot.get_state")),
		gone(ask(ctx, f, api, &f.pools, "pool.query")),
	)
	if err != nil {
		return err
	}
	f.mu.Lock()
	names := []string{}
	for _, pool := range f.pools {
		names = append(names, pool.Name)
	}
	f.mu.Unlock()
	return ask(ctx, f, api, &f.datasets, "pool.dataset.query",
		[]any{[]any{"id", "in", names}},
		map[string]any{"extra": map[string]any{"retrieve_children": false, "properties": []string{"used", "available"}}})
}

func (f *facts) askApps(ctx context.Context, api *session) error {
	return errors.Join(
		gone(ask(ctx, f, api, &f.apps, "app.query")),
		gone(ask(ctx, f, api, &f.machines, "vm.query")),
		// Every version has one of them.
		gone(ask(ctx, f, api, &f.containers, "container.query")),
		gone(ask(ctx, f, api, &f.instances, "virt.instance.query")),
	)
}

func (f *facts) askTemperatures(ctx context.Context, api *session) error {
	f.mu.Lock()
	names := []string{}
	for _, disk := range f.disks {
		names = append(names, disk.Name)
	}
	f.mu.Unlock()
	return ask(ctx, f, api, &f.temperatures, "disk.temperatures", names)
}

func (f *facts) askUpdate(ctx context.Context, api *session) error {
	return ask(ctx, f, api, &f.update, "update.status")
}

// workloads returns the containers of an app.
func (f *facts) workloads(name string) []workload {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, entry := range f.apps {
		if entry.Name == name {
			return entry.Workloads.Containers
		}
	}
	return nil
}

func (f *facts) setLoad(list []appLoad) {
	load := map[string]appLoad{}
	for _, entry := range list {
		load[entry.Name] = entry
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.load = load
}
