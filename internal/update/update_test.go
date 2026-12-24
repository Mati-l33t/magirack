package update

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

// published imitates GitHub with one release.
type published struct {
	tag     string
	files   map[string][]byte
	address string
}

func publish(t *testing.T, version string, program []byte) *published {
	t.Helper()
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	before := publicKey
	publicKey = base64.StdEncoding.EncodeToString(public)
	t.Cleanup(func() { publicKey = before })

	name := fmt.Sprintf("magirack_%s_%s_%s", version, runtime.GOOS, runtime.GOARCH)
	checksums := fmt.Appendf(nil, "%x  %s\n", sha256.Sum256(program), name)
	release := &published{tag: "v" + version, files: map[string][]byte{
		name:          program,
		checksumsFile: checksums,
		signatureFile: ed25519.Sign(private, checksums),
	}}
	server := httptest.NewServer(release)
	t.Cleanup(server.Close)
	release.address = server.URL
	return release
}

func (p *published) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/")
	if name == "latest" {
		type asset struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		}
		var assets []asset
		for file := range p.files {
			assets = append(assets, asset{file, p.address + "/" + file})
		}
		json.NewEncoder(w).Encode(map[string]any{
			"tag_name": p.tag, "html_url": "https://example.com/" + p.tag, "published_at": "2026-12-01T10:00:00Z", "assets": assets,
		})
		return
	}
	content, found := p.files[name]
	if !found {
		http.NotFound(w, r)
		return
	}
	w.Write(content)
}

func (p *published) program() string {
	for name := range p.files {
		if strings.HasPrefix(name, "magirack_") {
			return name
		}
	}
	return ""
}

func TestVersions(t *testing.T) {
	for _, text := range []string{"", "1", "1.2", "1.2.3-beta", "v1.2.3.4", "one"} {
		if _, err := ParseVersion(text); err == nil {
			t.Errorf("%q was accepted", text)
		}
	}
	order := []string{"0.1.0", "0.1.9", "v0.1.10", "0.2.0", "1.0.0"}
	for index := 1; index < len(order); index++ {
		older, _ := ParseVersion(order[index-1])
		newer, err := ParseVersion(order[index])
		if err != nil || !newer.NewerThan(older) || older.NewerThan(newer) || newer.NewerThan(newer) {
			t.Errorf("%s and %s are in the wrong order", older, newer)
		}
	}
}

type installation struct {
	*Installer
	restarts int
	// broken versions never answer.
	broken string
}

func newInstallation(t *testing.T, release *published) *installation {
	t.Helper()
	dir := t.TempDir()
	result := &installation{}
	program := filepath.Join(dir, "magirack")
	if err := os.WriteFile(program, []byte("0.1.0"), 0o755); err != nil {
		t.Fatal(err)
	}
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if running, _ := os.ReadFile(program); string(running) == result.broken {
			w.WriteHeader(http.StatusBadGateway)
		}
	}))
	t.Cleanup(app.Close)
	result.Installer = &Installer{
		Installed: Version{0, 1, 0},
		Program:   program,
		Progress:  filepath.Join(dir, "progress.json"),
		Health:    app.URL,
		Log:       quiet,
		address:   release.address + "/latest",
		restart:   func(context.Context) error { result.restarts++; return nil },
		probe: func(_ context.Context, program string) (string, error) {
			content, err := os.ReadFile(program)
			return string(content), err
		},
	}
	return result
}

func (i *installation) expect(t *testing.T, program, state string) {
	t.Helper()
	content, err := os.ReadFile(i.Program)
	if err != nil || string(content) != program {
		t.Errorf("the program is %q, not %q (%v)", content, program, err)
	}
	if progress := readProgress(i.Progress); progress == nil || progress.State != state {
		t.Errorf("the progress is %+v, not %s", progress, state)
	}
	if _, err := os.Stat(i.Program + ".new"); !errors.Is(err, os.ErrNotExist) {
		t.Error("the download was left behind")
	}
}

func TestInstall(t *testing.T) {
	i := newInstallation(t, publish(t, "0.2.0", []byte("0.2.0")))
	if err := i.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	i.expect(t, "0.2.0", StateDone)
	if i.restarts != 1 {
		t.Errorf("restarted %d times", i.restarts)
	}
}

func TestInstallSkipsOlderReleases(t *testing.T) {
	for _, version := range []string{"0.1.0", "0.0.9"} {
		i := newInstallation(t, publish(t, version, []byte(version)))
		if err := i.Run(t.Context()); err != nil {
			t.Fatal(err)
		}
		i.expect(t, "0.1.0", StateDone)
		if i.restarts != 0 {
			t.Errorf("restarted for %s", version)
		}
	}
}

func TestInstallRefusesUntrustedReleases(t *testing.T) {
	tests := map[string]struct {
		change func(*published)
		want   error
	}{
		"changed program":   {func(p *published) { p.files[p.program()] = []byte("evil") }, errChecksum},
		"changed checksums": {func(p *published) { p.files[checksumsFile] = append(p.files[checksumsFile], ' ') }, errSignature},
		"other signature":   {func(p *published) { p.files[signatureFile] = bytes.Repeat([]byte{1}, ed25519.SignatureSize) }, errSignature},
		"no signature":      {func(p *published) { delete(p.files, signatureFile) }, errMissing},
		// An old release that is offered under a new number keeps its old file name.
		"old release": {func(p *published) { p.tag = "v9.0.0" }, errMissing},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			release := publish(t, "0.2.0", []byte("0.2.0"))
			test.change(release)
			i := newInstallation(t, release)
			if err := i.Run(t.Context()); !errors.Is(err, test.want) {
				t.Errorf("got %v", err)
			}
			i.expect(t, "0.1.0", StateFailed)
			if i.restarts != 0 {
				t.Error("the app was restarted")
			}
		})
	}
}

func TestInstallNeedsKey(t *testing.T) {
	i := newInstallation(t, publish(t, "0.2.0", []byte("0.2.0")))
	publicKey = ""
	if err := i.Run(t.Context()); err == nil {
		t.Error("installed without a key")
	}
	i.expect(t, "0.1.0", StateFailed)
}

func TestInstallRefusesWrongProgram(t *testing.T) {
	i := newInstallation(t, publish(t, "0.2.0", []byte("0.3.0")))
	if err := i.Run(t.Context()); err == nil {
		t.Error("installed a program that reports another version")
	}
	i.expect(t, "0.1.0", StateFailed)
}

func TestInstallRollsBack(t *testing.T) {
	i := newInstallation(t, publish(t, "0.2.0", []byte("0.2.0")))
	i.broken = "0.2.0"
	i.healthLimit = 50 * time.Millisecond
	if err := i.Run(t.Context()); !errors.Is(err, errRolledBack) {
		t.Errorf("got %v", err)
	}
	i.expect(t, "0.1.0", StateFailed)
	if i.restarts != 2 {
		t.Errorf("restarted %d times", i.restarts)
	}
}

type memory map[string][]byte

func (m memory) Setting(key string, value any) (bool, error) {
	content, found := m[key]
	if !found {
		return false, nil
	}
	return true, json.Unmarshal(content, value)
}

func (m memory) SaveSetting(key string, value any) (err error) {
	m[key], err = json.Marshal(value)
	return err
}

func newChecker(t *testing.T, release *published) *Checker {
	t.Helper()
	dir := t.TempDir()
	paths := Paths{Request: filepath.Join(dir, "request"), Progress: filepath.Join(dir, "progress")}
	checker := NewChecker(Version{0, 1, 0}, paths, memory{}, quiet)
	checker.address = release.address + "/latest"
	return checker
}

func status(t *testing.T, checker *Checker) Status {
	t.Helper()
	status, err := checker.Status()
	if err != nil {
		t.Fatal(err)
	}
	return status
}

func TestCheck(t *testing.T) {
	release := publish(t, "0.2.0", nil)
	checker := newChecker(t, release)
	if before := status(t, checker); before.Available != nil || before.CheckedAt != nil || !before.Automatic {
		t.Errorf("before the first check: %+v", before)
	}
	if err := checker.Install(); !errors.Is(err, ErrNothingNew) {
		t.Errorf("install without an update: %v", err)
	}
	checker.Check(t.Context())
	after := status(t, checker)
	if after.Available == nil || after.Available.Version != "0.2.0" || after.Available.Page != "https://example.com/v0.2.0" {
		t.Errorf("after the check: %+v", after)
	}

	release.tag = "v0.1.0"
	checker.Check(t.Context())
	if same := status(t, checker); same.Available != nil || same.Problem != "" {
		t.Errorf("same version: %+v", same)
	}

	checker.address = release.address + "/nothing"
	checker.Check(t.Context())
	if none := status(t, checker); none.Problem != ErrNoRelease.Error() {
		t.Errorf("without a release: %+v", none)
	}
}

func TestCheckKeepsUpdateWhenOffline(t *testing.T) {
	release := publish(t, "0.2.0", nil)
	checker := newChecker(t, release)
	checker.Check(t.Context())
	checker.address = "http://127.0.0.1:1/"
	checker.Check(t.Context())
	if offline := status(t, checker); offline.Available == nil || offline.Problem != ErrOffline.Error() {
		t.Errorf("offline: %+v", offline)
	}
}

func TestAutomaticChoice(t *testing.T) {
	checker := newChecker(t, publish(t, "0.2.0", nil))
	if err := checker.SetAutomatic(false); err != nil {
		t.Fatal(err)
	}
	if status(t, checker).Automatic {
		t.Error("the choice was not saved")
	}
}

func TestRequest(t *testing.T) {
	checker := newChecker(t, publish(t, "0.2.0", nil))
	checker.Check(t.Context())
	if err := checker.Install(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(checker.paths.Request); err != nil {
		t.Error(err)
	}
	if waiting := status(t, checker).Progress; waiting == nil || waiting.State != StateWaiting || waiting.Version != "0.2.0" {
		t.Errorf("after the request: %+v", waiting)
	}

	checker.requestedAt = time.Now().Add(-startLimit - time.Second)
	if stuck := status(t, checker).Progress; stuck.State != StateFailed || stuck.Error != notStarted {
		t.Errorf("without an installer: %+v", stuck)
	}

	started := Progress{State: StateInstalling, Version: "0.2.0", StartedAt: time.Now().Unix()}
	if err := started.save(checker.paths.Progress); err != nil {
		t.Fatal(err)
	}
	if running := status(t, checker).Progress; running.State != StateInstalling {
		t.Errorf("while installing: %+v", running)
	}
	if late := checker.progress(time.Now().Add(installLimit + time.Minute)); late.State != StateFailed || late.Error != interrupted {
		t.Errorf("after a crash: %+v", late)
	}
}

func TestNoInstaller(t *testing.T) {
	release := publish(t, "0.2.0", nil)
	checker := NewChecker(Version{0, 1, 0}, Paths{}, memory{}, quiet)
	checker.address = release.address + "/latest"
	checker.Check(t.Context())
	if status := status(t, checker); status.Installable || status.Available == nil {
		t.Errorf("without an installer: %+v", status)
	}
	if err := checker.Install(); !errors.Is(err, ErrNotSupported) {
		t.Errorf("got %v", err)
	}
}
