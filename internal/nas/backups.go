package nas

import "context"

// Backups is a client of a server that keeps backups.
type Backups interface {
	// Backups lists everything on the server. It can take a while.
	Backups(ctx context.Context) (BackupList, error)
}

// BackupState sums up a server for backups in a few numbers.
type BackupState struct {
	// Machines counts what has backups here. A copy in a second store is the same machine.
	Machines int `json:"machines"`
	Count    int `json:"count"`
	// Newest is the Unix time of the latest backup, or nil without any.
	Newest *int64 `json:"newest"`
	// Failed names the jobs that did not succeed the last time they ran.
	Failed []string `json:"failed"`
	// Missing names the stores that the server cannot open.
	Missing []string `json:"missing"`
}

// BackupList is what a server for backups has on it.
type BackupList struct {
	Stores []BackupStore `json:"stores"`
	Groups []BackupGroup `json:"groups"`
	Jobs   []BackupJob   `json:"jobs"`
}

type BackupStore struct {
	Name string  `json:"name"`
	Note string  `json:"note"`
	Used float64 `json:"used"`
	Size float64 `json:"size"`
	// Saved tells how many times the backups would be bigger without
	// deduplication. It is nil before the first cleanup.
	Saved *float64 `json:"saved"`
	// FullAt is when the server expects the store to be full, or nil.
	FullAt *int64 `json:"fullAt"`
	// Problem is the reason why the store cannot be opened, or empty.
	Problem string `json:"problem"`
}

// BackupGroup holds all backups of one machine in one store.
type BackupGroup struct {
	Store     string `json:"store"`
	Namespace string `json:"namespace"`
	// Kind is KindVM, KindLXC or KindHost.
	Kind string `json:"kind"`
	ID   string `json:"id"`
	// Note is from the latest backup. Proxmox writes the name of the guest there.
	Note   string `json:"note"`
	Count  int    `json:"count"`
	Newest int64  `json:"newest"`
	// Size is what the latest backup would take without deduplication.
	Size float64 `json:"size"`
	// Verified and Broken count the backups that were checked.
	Verified int `json:"verified"`
	Broken   int `json:"broken"`
}

const KindHost = "host"

// Types of file systems that hold backups. Several stores can share a disk.
const (
	TypeStore    = "datastore"
	TypeSameDisk = "datastore on the same disk"
)

// Results of a job.
const (
	JobRunning = "running"
	JobOK      = "ok"
	JobWarning = "warning"
	JobFailed  = "failed"
)

// BackupJob is one run of a backup, a check, a cleanup or a copy.
type BackupJob struct {
	ID string `json:"id"`
	// Label says what it did, as in "Check".
	Label string `json:"label"`
	// Subject is the store or the machine that it was about.
	Subject   string `json:"subject"`
	StartedAt int64  `json:"startedAt"`
	// Duration is in seconds, and nil while it runs.
	Duration *int64 `json:"duration"`
	Status   string `json:"status"`
	// Message is the reason of a failure.
	Message string `json:"message"`
}
