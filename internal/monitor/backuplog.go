package monitor

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Mati-l33t/magirack/internal/proxmox"
)

// BackupResult is the outcome for one guest, read from the log of a backup task.
type BackupResult struct {
	TaskID    string   `json:"taskId"`
	StartedAt float64  `json:"startedAt"`
	Duration  *float64 `json:"duration"`
	OK        bool     `json:"ok"`
	Size      string   `json:"size"`
	Error     string   `json:"error"`
}

// RunningBackup tells how far a backup is.
type RunningBackup struct {
	TaskID string `json:"taskId"`
	// Waiting is true until another backup on the same server is done.
	Waiting   bool    `json:"waiting"`
	StartedAt float64 `json:"startedAt"`
	// Progress goes from 0 to 1. It is nil when Proxmox does not tell, as for containers.
	Progress *float64 `json:"progress"`
	// Usual is how many seconds the last complete one took. It is nil without one.
	Usual *float64 `json:"usual"`
}

// backupSection is the part of a backup log that belongs to one guest.
type backupSection struct {
	guest      int
	from, to   int
	started    time.Time
	finished   time.Time
	complete   bool
	successful bool
	size       string
	problem    string
}

const logTime = "2006-01-02 15:04:05"

var (
	backupStart    = regexp.MustCompile(`^INFO: Starting Backup of VM (\d+) `)
	backupDone     = regexp.MustCompile(`^INFO: Finished Backup of VM (\d+) `)
	backupFailed   = regexp.MustCompile(`^ERROR: Backup of VM (\d+) failed - (.+)`)
	backupStarted  = regexp.MustCompile(`^INFO: Backup started at (.+)`)
	backupFinished = regexp.MustCompile(`^INFO: (?:Backup finished|Failed) at (.+)`)
	backupWaits    = regexp.MustCompile(`^INFO: trying to get global lock - waiting`)
	backupProgress = regexp.MustCompile(`^INFO:\s+(\d{1,3})% \(`)
	backupSize     = regexp.MustCompile(`^INFO: archive file size: ([\d.]+) ?(.+)`)
)

// splitBackupLog separates the guests of a backup task. The log is the only
// place where Proxmox records the result of each guest.
func splitBackupLog(lines []string) []backupSection {
	var sections []backupSection
	var current *backupSection
	for index, line := range lines {
		if match := backupStart.FindStringSubmatch(line); match != nil {
			guest, _ := strconv.Atoi(match[1])
			sections = append(sections, backupSection{guest: guest, from: index, to: index + 1})
			current = &sections[len(sections)-1]
			continue
		}
		if current == nil {
			continue
		}
		if match := backupStarted.FindStringSubmatch(line); match != nil {
			current.started, _ = time.Parse(logTime, match[1])
		} else if match := backupFinished.FindStringSubmatch(line); match != nil {
			current.finished, _ = time.Parse(logTime, match[1])
		} else if match := backupSize.FindStringSubmatch(line); match != nil {
			current.size = match[1] + " " + match[2]
		} else if backupDone.MatchString(line) {
			current.complete, current.successful = true, true
		} else if match := backupFailed.FindStringSubmatch(line); match != nil {
			current.complete, current.problem = true, match[2]
		} else if current.complete {
			// Lines after the result belong to the whole job.
			continue
		}
		current.to = index + 1
	}
	return sections
}

// readBackupTask finds out what a backup task did.
func readBackupTask(task proxmox.Task, lines []string) backupTask {
	entry := backupTask{ended: task.EndedAt.Valid, results: backupResults(task.ID, task.StartedAt.Value, lines)}
	// Only a task for a single guest has a subject.
	guest, err := strconv.Atoi(task.Subject)
	single := err == nil
	if !entry.ended {
		if single {
			entry.saving, entry.startedAt, entry.progress = guest, task.StartedAt.Value, readProgress(lines)
			entry.waiting = len(lines) > 0 && backupWaits.MatchString(lines[len(lines)-1])
		}
		return entry
	}
	// A task can fail before it gets to the guest, or be stopped by somebody.
	if _, found := entry.results[guest]; single && !found && task.Status != "OK" && !strings.HasPrefix(task.Status, "WARNINGS") {
		duration := task.EndedAt.Value - task.StartedAt.Value
		entry.results[guest] = BackupResult{TaskID: task.ID, StartedAt: task.StartedAt.Value, Duration: &duration, Error: task.Status}
	}
	return entry
}

// readProgress finds the newest line about how far a virtual machine is.
func readProgress(lines []string) *float64 {
	for _, line := range slices.Backward(lines) {
		if match := backupProgress.FindStringSubmatch(line); match != nil {
			done, _ := strconv.ParseFloat(match[1], 64)
			return new(min(done/100, 1))
		}
	}
	return nil
}

// backupResults converts a log to results. The log has local times without a
// zone, so they are only used relative to the start of the task.
func backupResults(taskID string, taskStart float64, lines []string) map[int]BackupResult {
	results := map[int]BackupResult{}
	var first time.Time
	for _, section := range splitBackupLog(lines) {
		if first.IsZero() {
			first = section.started
		}
		if !section.complete {
			continue
		}
		result := BackupResult{
			TaskID:    taskID,
			StartedAt: taskStart,
			OK:        section.successful,
			Size:      section.size,
			Error:     section.problem,
		}
		if !section.started.IsZero() {
			result.StartedAt += section.started.Sub(first).Seconds()
			if !section.finished.IsZero() {
				duration := section.finished.Sub(section.started).Seconds()
				result.Duration = &duration
			}
		}
		results[section.guest] = result
	}
	return results
}
