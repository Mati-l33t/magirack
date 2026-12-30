package pbs

import (
	"cmp"
	"context"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Mati-l33t/magirack/internal/bounds"
	"github.com/Mati-l33t/magirack/internal/nas"
)

const (
	jobsRead       = 500
	jobsShown      = 100
	mostStores     = 100
	mostNamespaces = 100
	// mostGroups is for all stores together, and mostText for the text about one.
	mostGroups = 10_000
	mostText   = 200
	// patience is for the list of all backups. A slow server needs long for it.
	patience = 2 * time.Minute
	// newsTime is how long a failed job matters that never ran again.
	newsTime = 8 * 24 * time.Hour
)

// labels are the names of the jobs that are about backups. The server has
// others too, for example for updates.
var labels = map[string]string{
	"backup":             "Backup",
	"reader":             "Restore",
	"verify":             "Verify",
	"verify_group":       "Verify",
	"verify_snapshot":    "Verify",
	"verificationjob":    "Verify",
	"prune":              "Prune",
	"prunejob":           "Prune",
	"garbage_collection": "Garbage collection",
	"sync":               "Sync",
	"syncjob":            "Sync",
	"tape-backup":        "Tape backup",
	"tape-backup-job":    "Tape backup",
}

// errMany ends a list that no real server would send.
var errMany = errors.New("there are too many backups")

var kinds = map[string]string{"vm": nas.KindVM, "ct": nas.KindLXC, "host": nas.KindHost}

type job struct {
	ID       string `json:"upid"`
	Type     string `json:"worker_type"`
	Subject  string `json:"worker_id"`
	Started  int64  `json:"starttime"`
	Finished *int64 `json:"endtime"`
	Status   string `json:"status"`
}

// node reads the name of the server from the ID, as in "UPID:attic:0000…".
func (j job) node() string {
	_, rest, _ := strings.Cut(j.ID, ":")
	name, _, _ := strings.Cut(rest, ":")
	return name
}

func (j job) result() string {
	switch {
	case j.Finished == nil:
		return nas.JobRunning
	case j.Status == "OK":
		return nas.JobOK
	case strings.HasPrefix(j.Status, "WARNINGS"), j.Status == "unknown":
		return nas.JobWarning
	default:
		return nas.JobFailed
	}
}

// about turns "main:ct/101" into "LXC 101 in main", and "main:v-1f2e" into "main".
func (j job) about() string {
	store, rest, _ := strings.Cut(j.Subject, ":")
	group := rest[strings.LastIndex(rest, ":")+1:]
	kind, id, found := strings.Cut(group, "/")
	name, known := map[string]string{"vm": "VM ", "ct": "LXC ", "host": ""}[kind]
	if !found || !known {
		return store
	}
	// The ID of a single backup has its time behind it.
	id, _, _ = strings.Cut(id, "/")
	return name + id + " in " + store
}

func (c *Client) stores(ctx context.Context) ([]store, error) {
	var stores []store
	err := c.get(ctx, "status/datastore-usage", nil, &stores)
	slices.SortFunc(stores, func(a, b store) int { return cmp.Compare(a.Name, b.Name) })
	return stores[:min(len(stores), mostStores)], err
}

// jobs lists what the server did lately, the newest first.
func (c *Client) jobs(ctx context.Context) ([]job, error) {
	var jobs []job
	err := c.get(ctx, "nodes/localhost/tasks", url.Values{"limit": {strconv.Itoa(jobsRead)}}, &jobs)
	slices.SortStableFunc(jobs, func(a, b job) int { return cmp.Compare(b.Started, a.Started) })
	return jobs, err
}

// failedNow names the jobs whose last finished run was a failure.
func failedNow(jobs []job, now time.Time) []string {
	failed := []string{}
	seen := map[[2]string]bool{}
	for _, job := range jobs {
		label, known := labels[job.Type]
		key := [2]string{job.Type, job.Subject}
		if !known || job.Type == "reader" || job.Finished == nil || seen[key] {
			continue
		}
		seen[key] = true
		if name := label + " of " + job.about(); job.result() == nas.JobFailed && now.Sub(time.Unix(*job.Finished, 0)) < newsTime && !slices.Contains(failed, name) {
			failed = append(failed, name)
		}
	}
	return failed
}

type group struct {
	Kind   string `json:"backup-type"`
	ID     string `json:"backup-id"`
	Count  int    `json:"backup-count"`
	Newest int64  `json:"last-backup"`
}

// machine is what a group belongs to, whatever store it is in.
type machine struct{ namespace, kind, id string }

// namespaces lists the parts of a store. The first one has no name.
func (c *Client) namespaces(ctx context.Context, store string) ([]string, error) {
	var entries []struct {
		Name string `json:"ns"`
	}
	if err := c.get(ctx, "admin/datastore/"+url.PathEscape(store)+"/namespace", nil, &entries); err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range entries[:min(len(entries), mostNamespaces)] {
		names = append(names, entry.Name)
	}
	return names, nil
}

// within asks for one part of a store.
func within(namespace string) url.Values {
	if namespace == "" {
		return nil
	}
	return url.Values{"ns": {namespace}}
}

// groups lists the machines with backups in a store, without looking into the backups.
func (c *Client) groups(ctx context.Context, store string) (map[machine]group, error) {
	namespaces, err := c.namespaces(ctx, store)
	if err != nil {
		return nil, err
	}
	all := map[machine]group{}
	for _, namespace := range namespaces {
		err := each(ctx, c, "admin/datastore/"+url.PathEscape(store)+"/groups", within(namespace), func(group group) error {
			if len(all) >= mostGroups || len(group.ID) > mostText {
				return errMany
			}
			all[machine{namespace, group.Kind, group.ID}] = group
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return all, nil
}

type snapshot struct {
	Kind         string  `json:"backup-type"`
	ID           string  `json:"backup-id"`
	Time         int64   `json:"backup-time"`
	Comment      string  `json:"comment"`
	Size         float64 `json:"size"`
	Verification struct {
		State string `json:"state"`
	} `json:"verification"`
}

// contents lists the backups in a store, for up to the given number of machines.
func (c *Client) contents(ctx context.Context, store string, most int) ([]nas.BackupGroup, error) {
	namespaces, err := c.namespaces(ctx, store)
	if err != nil {
		return nil, err
	}
	var list []nas.BackupGroup
	for _, namespace := range namespaces {
		groups := groups{}
		err := each(ctx, c, "admin/datastore/"+url.PathEscape(store)+"/snapshots", within(namespace), func(snapshot snapshot) error {
			groups.add(snapshot)
			if len(list)+len(groups) > most || len(snapshot.ID) > mostText {
				return errMany
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		list = append(list, groups.list(store, namespace)...)
	}
	return list, nil
}

// listKept is how long a list is used again. The server looks into every backup
// for a new one, so open pages must not ask for it all the time.
const listKept = time.Minute

// Backups lists everything on the server.
func (c *Client) Backups(ctx context.Context) (nas.BackupList, error) {
	c.listing.Lock()
	defer c.listing.Unlock()
	if time.Since(c.listedAt) < listKept {
		return c.list, nil
	}
	list, err := c.readBackups(ctx)
	if err != nil {
		return nas.BackupList{}, err
	}
	bounds.Clamp(&list)
	c.list, c.listedAt = list, time.Now()
	return list, nil
}

func (c *Client) readBackups(ctx context.Context) (nas.BackupList, error) {
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()
	list := nas.BackupList{Stores: []nas.BackupStore{}, Groups: []nas.BackupGroup{}, Jobs: []nas.BackupJob{}}
	stores, err := c.stores(ctx)
	if err != nil {
		return list, err
	}
	for _, store := range stores {
		list.Stores = append(list.Stores, store.describe(time.Now()))
		if store.Error != "" || store.Total == 0 {
			continue
		}
		groups, err := c.contents(ctx, store.Name, mostGroups-len(list.Groups))
		if optional(err) != nil {
			return list, err
		}
		if err != nil {
			// The other stores are still worth showing.
			list.Stores[len(list.Stores)-1].Problem = "its backups cannot be read"
		}
		list.Groups = append(list.Groups, groups...)
	}
	jobs, err := c.jobs(ctx)
	if optional(err) != nil {
		return list, err
	}
	for _, job := range jobs {
		if label, known := labels[job.Type]; known && len(list.Jobs) < jobsShown {
			list.Jobs = append(list.Jobs, job.describe(label))
		}
	}
	bounds.Clamp(&list)
	return list, nil
}

func (s store) describe(now time.Time) nas.BackupStore {
	store := nas.BackupStore{Name: s.Name, Note: firstLine(s.Comment), Used: s.Used, Size: s.Total, Problem: s.Error}
	if s.Cleanup.Stored > 0 {
		store.Saved = new(s.Cleanup.Indexed / s.Cleanup.Stored)
	}
	if s.FullAt > now.Unix() {
		store.FullAt = &s.FullAt
	}
	return store
}

func (j job) describe(label string) nas.BackupJob {
	entry := nas.BackupJob{ID: j.ID, Label: label, Subject: j.about(), StartedAt: j.Started, Status: j.result()}
	if j.Finished != nil {
		entry.Duration = new(max(0, *j.Finished-j.Started))
	}
	if entry.Status == nas.JobFailed || entry.Status == nas.JobWarning {
		entry.Message = j.Status
	}
	return entry
}

// groups puts the backups of each machine together.
type groups map[[2]string]*nas.BackupGroup

func (g groups) add(snapshot snapshot) {
	kind, known := kinds[snapshot.Kind]
	if !known {
		return
	}
	key := [2]string{kind, snapshot.ID}
	group := g[key]
	if group == nil {
		group = &nas.BackupGroup{Kind: kind, ID: snapshot.ID}
		g[key] = group
	}
	group.Count++
	if snapshot.Time >= group.Newest {
		group.Newest, group.Size, group.Note = snapshot.Time, snapshot.Size, firstLine(snapshot.Comment)
	}
	switch snapshot.Verification.State {
	case "ok":
		group.Verified++
	case "failed":
		group.Verified++
		group.Broken++
	}
}

func (g groups) list(store, namespace string) []nas.BackupGroup {
	list := []nas.BackupGroup{}
	for _, group := range g {
		group.Store, group.Namespace = store, namespace
		list = append(list, *group)
	}
	slices.SortFunc(list, func(a, b nas.BackupGroup) int {
		number := func(id string) int { value, _ := strconv.Atoi(id); return value }
		return cmp.Or(cmp.Compare(number(a.ID), number(b.ID)), cmp.Compare(a.ID, b.ID), cmp.Compare(a.Kind, b.Kind))
	})
	return list
}

func firstLine(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	if letters := []rune(line[:min(len(line), 4*mostText)]); len(letters) > mostText {
		return string(letters[:mostText]) + "…"
	}
	return line
}
