// Package images finds out which containers run an image that has a newer version.
package images

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/Mati-l33t/magirack/internal/registry"
)

const (
	setting = "image-updates"

	checkInterval = 12 * time.Hour
	retryInterval = 2 * time.Hour
	lookAround    = 20 * time.Second
	checkTimeout  = 5 * time.Minute
	// mostGuesses is how many versions are compared to find out which one an image is.
	mostGuesses = 40
	// atOnce is how many images are looked up at the same time.
	atOnce = 4
	// forgetAfter is how long the result for an image that nobody uses is kept.
	forgetAfter = 7 * 24 * time.Hour
)

// Image is what a container runs.
type Image struct {
	// Name is the one that the container was created with, for example "ghcr.io/owner/app:latest".
	Name string
	// Digests are those under which the image was downloaded. An image that was
	// built on the same computer has none.
	Digests      []string
	Architecture string
	// Version is empty when the image does not tell it.
	Version string
}

func (i Image) key() string { return i.Name + " " + i.Architecture }

// Update is a newer version of an image.
type Update struct {
	// ID stays the same until there is another version.
	ID string `json:"id"`
	// Version is empty when the image does not tell it.
	Version string `json:"version"`
	// Created is a Unix time, or zero.
	Created int64 `json:"created"`
	// Tag is set when the container is fixed to a version. It then needs this other tag.
	Tag string `json:"tag"`
	// Rebuild means that it is the same version, built once more.
	Rebuild bool `json:"rebuild"`
	// Pending is true while the registry has not told the version yet.
	Pending bool `json:"-"`
}

// Registry is where images come from.
type Registry interface {
	Digest(ctx context.Context, image registry.Reference) (string, error)
	Describe(ctx context.Context, image registry.Reference, digest, architecture string) (registry.Image, error)
	Tags(ctx context.Context, image registry.Reference) ([]string, error)
}

// Settings stores the results, so that they are there right after a start.
type Settings interface {
	Setting(key string, value any) (bool, error)
	SaveSetting(key string, value any) error
}

// result is what a registry said about an image.
type result struct {
	Digest string `json:"digest"`
	// Version and Created belong to the digest. They are only looked up when a
	// container has another one, because registries count it as a download.
	Version   string `json:"version"`
	Created   int64  `json:"created"`
	Described bool   `json:"described"`
	// Newer is the highest tag above the one in use.
	Newer string `json:"newer"`
	// CheckedAt is when the registry answered last, and Due when to ask again.
	CheckedAt int64 `json:"checkedAt"`
	// Private means that the registry does not show the image to everybody.
	Private bool  `json:"private"`
	Due     int64 `json:"due"`
	UsedAt  int64 `json:"usedAt"`
	// Compared are the digests of the images that were in use at that time.
	Compared []string `json:"compared"`
}

type saved struct {
	// Off is set by owners who do not want registries to be asked.
	Off     bool              `json:"off"`
	Results map[string]result `json:"results"`
	// Names are the versions of images that do not tell theirs, by their digest.
	// They are empty for those that were not found.
	Names map[string]name `json:"names"`
}

type name struct {
	Version string `json:"version"`
	UsedAt  int64  `json:"usedAt"`
}

type Checker struct {
	registry Registry
	settings Settings
	log      *slog.Logger
	now      func() time.Time
	// patience is how long one search may take.
	patience time.Duration
	wake     chan struct{}
	stop     context.CancelFunc
	done     sync.WaitGroup

	mu    sync.Mutex
	state saved
	// asked is set when the owner wants to know it now.
	asked bool
	busy  bool
	// used holds the images of all containers. Those with the same name can still differ.
	used map[string][]Image
	// servers holds the same images by the server that they are on.
	servers map[string][]Image
}

func NewChecker(source Registry, settings Settings, log *slog.Logger) (*Checker, error) {
	checker := &Checker{
		registry: source, settings: settings, log: log, now: time.Now, patience: checkTimeout, wake: make(chan struct{}, 1), used: map[string][]Image{}, servers: map[string][]Image{},
	}
	if _, err := settings.Setting(setting, &checker.state); err != nil {
		return nil, err
	}
	if checker.state.Results == nil {
		checker.state.Results = map[string]result{}
	}
	if checker.state.Names == nil {
		checker.state.Names = map[string]name{}
	}
	return checker, nil
}

// Start looks for newer versions until Close.
func (c *Checker) Start() {
	ctx, stop := context.WithCancel(context.Background())
	c.stop = stop
	c.done.Go(func() {
		ticker := time.NewTicker(lookAround)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			case <-c.wake:
			}
			c.check(ctx)
		}
	})
}

func (c *Checker) Close() {
	c.stop()
	c.done.Wait()
}

// Track takes the images that are in use on a server now.
func (c *Checker) Track(server string, list []Image) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.servers[server] = list
	clear(c.used)
	var all []Image
	for _, name := range slices.Sorted(maps.Keys(c.servers)) {
		all = append(all, c.servers[name]...)
	}
	added := false
	for _, image := range all {
		if _, valid := registry.Parse(image.Name); !valid || len(image.Digests) == 0 {
			continue
		}
		key := image.key()
		c.used[key] = append(c.used[key], image)
		known, found := c.state.Results[key]
		if found && known.Compared != nil && !slices.ContainsFunc(image.Digests, func(digest string) bool { return slices.Contains(known.Compared, digest) }) {
			// It was just updated, and can be newer than what the registry said last.
			known.Due = 0
			c.state.Results[key] = known
		}
		added = added || known.Due == 0
	}
	if added {
		c.hurry()
	}
}

// hurry starts the next search without waiting.
func (c *Checker) hurry() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// Find returns the newer version of an image, or nil.
func (c *Checker) Find(image Image) *Update {
	c.mu.Lock()
	defer c.mu.Unlock()
	known, found := c.state.Results[image.key()]
	switch {
	case !found || known.Due == 0 || c.state.Off || len(image.Digests) == 0:
		return nil
	case known.Newer != "":
		return &Update{ID: known.Newer, Version: registry.Clean(known.Newer), Tag: known.Newer}
	case known.Digest == "" || slices.Contains(image.Digests, known.Digest):
		return nil
	}
	version, current := cmp.Or(known.Version, c.state.Names[known.Digest].Version), c.versionOf(image)
	return &Update{
		ID: known.Digest, Version: version, Created: known.Created, Rebuild: version != "" && version == current, Pending: !known.Described,
	}
}

// Version returns the version of an image, also of many that do not tell it.
func (c *Checker) Version(image Image) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.versionOf(image)
}

// versionOf needs the lock to be held.
func (c *Checker) versionOf(image Image) string {
	if image.Version != "" {
		return image.Version
	}
	for _, digest := range image.Digests {
		if known := c.state.Names[digest]; known.Version != "" {
			return known.Version
		}
	}
	return ""
}

// Status is what the browser shows.
type Status struct {
	Automatic bool `json:"automatic"`
	Checking  bool `json:"checking"`
	// Images is how many different ones are in use.
	Images int `json:"images"`
	// CheckedAt is when a registry answered last, or nil.
	CheckedAt *int64 `json:"checkedAt"`
	// Private are images that the registry does not show to everybody, and Silent
	// those whose registry has not answered yet.
	Private []string `json:"private"`
	Silent  []string `json:"silent"`
}

func (c *Checker) Status() Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	status := Status{Automatic: !c.state.Off, Checking: c.asked || c.busy, Images: len(c.used), Private: []string{}, Silent: []string{}}
	for _, key := range slices.Sorted(maps.Keys(c.used)) {
		known := c.state.Results[key]
		switch {
		case known.Private:
			status.Private = append(status.Private, c.used[key][0].Name)
		case known.CheckedAt == 0 && known.Due != 0:
			status.Silent = append(status.Silent, c.used[key][0].Name)
		case known.CheckedAt != 0 && (status.CheckedAt == nil || known.CheckedAt > *status.CheckedAt):
			status.CheckedAt = new(known.CheckedAt)
		}
	}
	return status
}

// SetAutomatic turns the search on or off.
func (c *Checker) SetAutomatic(automatic bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.state.Off = !automatic
	c.hurry()
	return c.settings.SaveSetting(setting, c.state)
}

// Check asks for all images soon. Status tells when it is done.
func (c *Checker) Check() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.asked = !c.state.Off
	c.hurry()
}

func (c *Checker) check(ctx context.Context) {
	now := c.now()
	due := map[string][]Image{}
	previous := map[string]result{}
	c.mu.Lock()
	if c.state.Off {
		c.mu.Unlock()
		return
	}
	all := c.asked
	for key, list := range c.used {
		if known := c.state.Results[key]; all || known.Due <= now.Unix() {
			due[key], previous[key] = list, known
		}
	}
	names := maps.Clone(c.state.Names)
	c.asked, c.busy = false, len(due) > 0
	c.mu.Unlock()
	if len(due) == 0 {
		return
	}

	closing := ctx
	ctx, cancel := context.WithTimeout(ctx, c.patience)
	defer cancel()
	results, fresh := map[string]result{}, map[string]name{}
	var collecting sync.Mutex
	lookUp := func(key string) {
		found, err := c.ask(ctx, due[key], previous[key])
		if closing.Err() != nil {
			return
		}
		var versions map[string]string
		found.Compared = nil
		found.Due = now.Add(checkInterval).Unix()
		if err != nil {
			c.log.Info("looking for a newer image", "image", due[key][0].Name, "error", err)
			if found.Private = errors.Is(err, registry.ErrPrivate); !found.Private {
				found.Due = now.Add(retryInterval).Unix()
			}
		} else {
			found.CheckedAt = now.Unix()
			if outdated(due[key], found.Digest) && !found.Described {
				found.Due = now.Add(retryInterval).Unix()
			}
			versions = c.identify(ctx, due[key], found, names)
		}
		for _, image := range due[key] {
			found.Compared = append(found.Compared, image.Digests...)
		}
		collecting.Lock()
		defer collecting.Unlock()
		results[key] = found
		for digest, version := range versions {
			fresh[digest] = name{version, now.Unix()}
		}
	}
	var working sync.WaitGroup
	places := make(chan struct{}, atOnce)
	for _, key := range slices.Sorted(maps.Keys(due)) {
		places <- struct{}{}
		working.Go(func() {
			defer func() { <-places }()
			lookUp(key)
		})
	}
	working.Wait()

	// All results show up together, so that there is one message about them.
	c.mu.Lock()
	defer c.mu.Unlock()
	c.busy = false
	maps.Copy(c.state.Results, results)
	maps.Copy(c.state.Names, fresh)
	maps.DeleteFunc(c.state.Names, func(_ string, known name) bool { return now.Sub(time.Unix(known.UsedAt, 0)) > forgetAfter })
	for key, known := range c.state.Results {
		if _, used := c.used[key]; used {
			known.UsedAt = now.Unix()
			c.state.Results[key] = known
		} else if now.Sub(time.Unix(known.UsedAt, 0)) > forgetAfter {
			delete(c.state.Results, key)
		}
	}
	if err := c.settings.SaveSetting(setting, c.state); err != nil {
		c.log.Error("saving the versions of images", "error", err)
	}
}

// outdated tells whether one of the images is not the one with the digest.
func outdated(list []Image, digest string) bool {
	return slices.ContainsFunc(list, func(used Image) bool { return !slices.Contains(used.Digests, digest) })
}

// ask returns what is new, or the previous result with an error.
func (c *Checker) ask(ctx context.Context, list []Image, previous result) (result, error) {
	image := list[0]
	reference, _ := registry.Parse(image.Name)
	digest, err := c.registry.Digest(ctx, reference)
	if err != nil {
		return previous, err
	}
	found := result{Digest: digest}
	if digest == previous.Digest && previous.Described {
		found.Version, found.Created, found.Described = previous.Version, previous.Created, true
	} else if outdated(list, digest) {
		if newest, err := c.registry.Describe(ctx, reference, digest, image.Architecture); err == nil {
			found.Version, found.Created, found.Described = registry.VersionOf(newest.Labels), newest.Created, true
		} else {
			// It is still known that there is something newer.
			c.log.Info("reading the version of an image", "image", image.Name, "error", err)
		}
	}
	if registry.IsVersion(reference.Tag) {
		tags, err := c.registry.Tags(ctx, reference)
		if err != nil {
			return previous, err
		}
		found.Newer = registry.Newest(reference.Tag, tags)
	}
	return found, nil
}

// identify finds the versions of images that do not tell theirs, by their
// digest. It compares them with the numbered versions, of which one is mostly
// the same image. A version is empty when there is none.
func (c *Checker) identify(ctx context.Context, list []Image, found result, names map[string]name) map[string]string {
	versions, wanted := map[string]string{}, map[string]bool{}
	want := func(digest string) {
		if known, asked := names[digest]; asked {
			versions[digest] = known.Version
		} else {
			wanted[digest] = true
		}
	}
	for _, image := range list {
		if image.Version == "" {
			for _, digest := range image.Digests {
				want(digest)
			}
		}
	}
	if found.Described && found.Version == "" {
		want(found.Digest)
	}
	if len(wanted) == 0 {
		return versions
	}
	reference, _ := registry.Parse(list[0].Name)
	tags, err := c.registry.Tags(ctx, reference)
	if err != nil {
		c.log.Info("reading the versions of an image", "image", list[0].Name, "error", err)
		return versions
	}
	numbered, complete := registry.Versions(tags), true
	for _, tag := range numbered[:min(len(numbered), mostGuesses)] {
		reference.Tag = tag
		digest, err := c.registry.Digest(ctx, reference)
		if errors.Is(err, registry.ErrBusy) || ctx.Err() != nil {
			// The next search goes on.
			return versions
		}
		complete = complete && (err == nil || errors.Is(err, registry.ErrPrivate))
		if wanted[digest] {
			versions[digest] = registry.Clean(tag)
			delete(wanted, digest)
		}
		if len(wanted) == 0 {
			return versions
		}
	}
	if complete {
		for digest := range wanted {
			versions[digest] = ""
		}
	}
	return versions
}
