package update

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

const (
	StateWaiting    = "waiting"
	StateInstalling = "installing"
	StateDone       = "done"
	StateFailed     = "failed"
)

// Progress describes the last installation. The installer writes it and the
// app reads it.
type Progress struct {
	State   string `json:"state"`
	Version string `json:"version"`
	Error   string `json:"error"`
	// StartedAt is a Unix time.
	StartedAt int64 `json:"startedAt"`
}

// readProgress returns nil when nothing has been installed since the last boot.
func readProgress(path string) *Progress {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var progress Progress
	if json.Unmarshal(content, &progress) != nil {
		return nil
	}
	return &progress
}

func (p Progress) save(path string) error {
	content, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return replaceFile(path, content, 0o644)
}

// replaceFile never leaves a half-written file behind.
func replaceFile(path string, content []byte, mode os.FileMode) error {
	file, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(content)
	if err == nil {
		err = file.Chmod(mode)
	}
	if err == nil {
		err = file.Sync()
	}
	if closing := file.Close(); err == nil {
		err = closing
	}
	if err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

func unix(moment time.Time) *int64 {
	if moment.IsZero() {
		return nil
	}
	seconds := moment.Unix()
	return &seconds
}
