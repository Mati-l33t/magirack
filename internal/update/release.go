package update

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"runtime"
	"time"
)

// These can be changed at build time with -ldflags "-X", for example to test
// an update before it is published.
var (
	latestRelease = "https://api.github.com/repos/Mati-l33t/magirack/releases/latest"
	// publicKey is the base64 Ed25519 key that belongs to the releases.
	// Nothing is installed without it.
	publicKey = "Yd0egknbLVbGsHM6RRBBQYszSmTpkZ+D8KSPWYTE67o="
)

const (
	checksumsFile = "checksums.txt"
	signatureFile = "checksums.txt.sig"

	maxDescription = 1 << 20
	maxProgram     = 200 << 20
)

var (
	ErrNoRelease = errors.New("there is no public release yet")
	ErrOffline   = errors.New("GitHub did not answer")
	errSignature = errors.New("the signature of the release is not valid")
	errChecksum  = errors.New("the download is damaged")
	errMissing   = errors.New("the release has no program for this computer")
)

// Release is a published version.
type Release struct {
	Version Version
	// Page describes what is new.
	Page        string
	PublishedAt time.Time

	files map[string]string
}

// latest reads the newest release. GitHub leaves out drafts and previews.
func latest(ctx context.Context, client *http.Client, address string) (*Release, error) {
	content, err := download(ctx, client, address, maxDescription)
	if err != nil {
		return nil, err
	}
	var answer struct {
		Tag         string    `json:"tag_name"`
		Page        string    `json:"html_url"`
		PublishedAt time.Time `json:"published_at"`
		Assets      []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(content, &answer); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrOffline, err)
	}
	version, err := ParseVersion(answer.Tag)
	if err != nil {
		return nil, err
	}
	release := &Release{Version: version, PublishedAt: answer.PublishedAt, files: map[string]string{}}
	if page, err := url.Parse(answer.Page); err == nil && page.Scheme == "https" {
		release.Page = answer.Page
	}
	for _, asset := range answer.Assets {
		release.files[asset.Name] = asset.URL
	}
	return release, nil
}

// program downloads the program for this computer. The signature covers the
// checksums, and the name in the checksums contains the version, so an old
// program cannot be passed off as a new one.
func (r *Release) program(ctx context.Context, client *http.Client, key ed25519.PublicKey) ([]byte, error) {
	name := fmt.Sprintf("magirack_%s_%s_%s", r.Version, runtime.GOOS, runtime.GOARCH)
	if r.files[name] == "" || r.files[checksumsFile] == "" || r.files[signatureFile] == "" {
		return nil, errMissing
	}
	checksums, err := download(ctx, client, r.files[checksumsFile], maxDescription)
	if err != nil {
		return nil, err
	}
	signature, err := download(ctx, client, r.files[signatureFile], maxDescription)
	if err != nil {
		return nil, err
	}
	if !ed25519.Verify(key, checksums, signature) {
		return nil, errSignature
	}
	expected, err := checksum(checksums, name)
	if err != nil {
		return nil, err
	}
	content, err := download(ctx, client, r.files[name], maxProgram)
	if err != nil {
		return nil, err
	}
	if actual := sha256.Sum256(content); !bytes.Equal(actual[:], expected) {
		return nil, errChecksum
	}
	return content, nil
}

// checksum finds a file in the output of sha256sum.
func checksum(list []byte, name string) ([]byte, error) {
	for line := range bytes.Lines(list) {
		fields := bytes.Fields(line)
		if len(fields) == 2 && string(bytes.TrimPrefix(fields[1], []byte("*"))) == name {
			return hex.DecodeString(string(fields[0]))
		}
	}
	return nil, errMissing
}

func download(ctx context.Context, client *http.Client, address string, limit int64) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrOffline, err)
	}
	defer response.Body.Close()
	switch {
	case response.StatusCode == http.StatusNotFound:
		return nil, ErrNoRelease
	case response.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("%w: %s", ErrOffline, response.Status)
	}
	content, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrOffline, err)
	}
	if int64(len(content)) > limit {
		return nil, errors.New("the download is too large")
	}
	return content, nil
}

func releaseKey() (ed25519.PublicKey, error) {
	key, err := base64.StdEncoding.DecodeString(publicKey)
	if err != nil || len(key) != ed25519.PublicKeySize {
		return nil, errors.New("this build cannot check the signature of releases")
	}
	return key, nil
}
