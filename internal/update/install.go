package update

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

const (
	installTimeout = 10 * time.Minute
	// defaultHealthLimit is how long a new version may take to answer.
	defaultHealthLimit = 30 * time.Second
	healthInterval     = 500 * time.Millisecond
)

// service is the systemd unit of the app.
var service = "magirack"

var errRolledBack = errors.New("the new version did not start, so the old one is back")

// Installer replaces the program and restarts the app. It has to run as root.
type Installer struct {
	// Installed is the running version.
	Installed Version
	// Program is the file to replace.
	Program string
	// Progress is where the app looks for the result.
	Progress string
	// Health is an address of the app that answers once it runs.
	Health string
	Log    *slog.Logger

	address     string
	healthLimit time.Duration
	restart     func(context.Context) error
	// probe runs a downloaded program and returns its version.
	probe func(ctx context.Context, program string) (string, error)
}

// Run installs the newest release and writes down how it went.
func (i *Installer) Run(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, installTimeout)
	defer cancel()
	if i.address == "" {
		i.address = latestRelease
	}
	if i.healthLimit == 0 {
		i.healthLimit = defaultHealthLimit
	}
	if i.restart == nil {
		i.restart = restartService
	}
	if i.probe == nil {
		i.probe = programVersion
	}

	progress := Progress{State: StateInstalling, StartedAt: time.Now().Unix()}
	if err := progress.save(i.Progress); err != nil {
		return err
	}
	installed, err := i.install(ctx, &progress)
	progress.State = StateDone
	if err != nil {
		progress.State, progress.Error = StateFailed, err.Error()
	}
	switch {
	case err != nil:
	case installed == i.Installed:
		i.Log.Info("there is no newer version", "installed", installed)
	default:
		i.Log.Info("updated", "from", i.Installed, "to", installed)
	}
	return errors.Join(err, progress.save(i.Progress))
}

func (i *Installer) install(ctx context.Context, progress *Progress) (Version, error) {
	key, err := releaseKey()
	if err != nil {
		return i.Installed, err
	}
	client := &http.Client{}
	release, err := latest(ctx, client, i.address)
	if err != nil {
		return i.Installed, err
	}
	if !release.Version.NewerThan(i.Installed) {
		return i.Installed, nil
	}
	progress.Version = release.Version.String()
	if err := progress.save(i.Progress); err != nil {
		return i.Installed, err
	}
	content, err := release.program(ctx, client, key)
	if err != nil {
		return i.Installed, err
	}
	return release.Version, i.swap(ctx, release.Version, content)
}

// swap puts the new program in place and returns to the old one if the app
// does not come back.
func (i *Installer) swap(ctx context.Context, version Version, content []byte) error {
	candidate := i.Program + ".new"
	previous := i.Program + ".previous"
	if err := replaceFile(candidate, content, 0o755); err != nil {
		return err
	}
	defer os.Remove(candidate)
	if reported, err := i.probe(ctx, candidate); err != nil || reported != version.String() {
		return fmt.Errorf("the new version does not run on this computer: %w", errors.Join(err, errMismatch(reported, version)))
	}

	old, err := os.ReadFile(i.Program)
	if err != nil {
		return err
	}
	if err := replaceFile(previous, old, 0o755); err != nil {
		return err
	}
	if err := os.Rename(candidate, i.Program); err != nil {
		return err
	}
	err = i.restart(ctx)
	if err == nil {
		err = i.healthy(ctx)
	}
	if err == nil {
		return nil
	}

	i.Log.Error("the new version failed", "version", version, "error", err)
	// The old version has to come back even when the time is up.
	ctx = context.WithoutCancel(ctx)
	if err := os.Rename(previous, i.Program); err != nil {
		return err
	}
	if err := i.restart(ctx); err != nil {
		return err
	}
	return errRolledBack
}

func errMismatch(reported string, expected Version) error {
	if reported == expected.String() {
		return nil
	}
	return fmt.Errorf("it reports version %q instead of %s", reported, expected)
}

// healthy waits until the app answers.
func (i *Installer) healthy(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, i.healthLimit)
	defer cancel()
	client := &http.Client{Timeout: 5 * time.Second}
	for {
		_, err := download(ctx, client, i.Health, maxDescription)
		if err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(healthInterval):
		}
	}
}

func restartService(ctx context.Context) error {
	return run(exec.CommandContext(ctx, "systemctl", "restart", service+".service"))
}

func programVersion(ctx context.Context, program string) (string, error) {
	output, err := exec.CommandContext(ctx, program, "version").Output()
	return string(trimLine(output)), err
}

func trimLine(output []byte) []byte {
	for len(output) > 0 && (output[len(output)-1] == '\n' || output[len(output)-1] == '\r') {
		output = output[:len(output)-1]
	}
	return output
}

func run(command *exec.Cmd) error {
	output, err := command.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %w: %s", filepath.Base(command.Path), err, trimLine(output))
	}
	return nil
}
