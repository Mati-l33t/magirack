// Package icons provides app icons from the selfh.st collection and from uploads.
//
// The collection is published at https://selfh.st/icons under CC BY 4.0.
package icons

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/Mati-l33t/magirack/internal/store"
)

const (
	downloadAttempts = 3
	retryDelay       = 400 * time.Millisecond
	collection       = "https://cdn.jsdelivr.net/gh/selfhst/icons@main/"
	catalogMaxAge    = 7 * 24 * time.Hour
	downloadLimit    = 8 << 20
	uploadPrefix     = "upload-"
	unusedIconAge    = 24 * time.Hour
	resultLimit      = 48
	requestTimeout   = 15 * time.Second

	MaxUploadSize = 1 << 20
)

var (
	ErrUnknown     = errors.New("there is no such icon")
	ErrUnsupported = errors.New("use a PNG, JPEG, WebP, GIF, SVG or ICO image")
	ErrUnavailable = errors.New("the icon collection cannot be reached")
)

type Entry struct {
	ID   string `json:"id"`
	Name string `json:"name"`

	extension string
	key       string
}

type Library struct {
	store *store.Store
	http  *http.Client

	mu      sync.Mutex
	catalog []Entry
	loaded  time.Time
}

func NewLibrary(store *store.Store) *Library {
	return &Library{store: store, http: &http.Client{Timeout: requestTimeout}}
}

// Search returns the best matches first.
func (l *Library) Search(ctx context.Context, query string) ([]Entry, error) {
	catalog, err := l.entries(ctx)
	if err != nil {
		return nil, err
	}
	return search(catalog, query), nil
}

func search(catalog []Entry, query string) []Entry {
	wanted := simplify(query)
	type match struct {
		Entry
		rank int
	}
	matches := []match{}
	for _, entry := range catalog {
		switch {
		case entry.key == wanted:
			matches = append(matches, match{entry, 0})
		case strings.HasPrefix(entry.key, wanted):
			matches = append(matches, match{entry, 1})
		case strings.Contains(entry.key, wanted):
			matches = append(matches, match{entry, 2})
		// A guest called "jellyfin-tv" should still find Jellyfin.
		case len(entry.key) > 3 && strings.Contains(wanted, entry.key):
			matches = append(matches, match{entry, 3})
		}
	}
	slices.SortStableFunc(matches, func(a, b match) int {
		return cmp.Or(a.rank-b.rank, len(a.key)-len(b.key), strings.Compare(a.Name, b.Name))
	})
	entries := make([]Entry, min(len(matches), resultLimit))
	for index := range entries {
		entries[index] = matches[index].Entry
	}
	return entries
}

// Match finds the icon of a container by its image and name. It returns an
// empty ID when nothing fits well.
func (l *Library) Match(ctx context.Context, image, name string) (string, error) {
	catalog, err := l.entries(ctx)
	if err != nil {
		return "", err
	}
	return match(catalog, image, name), nil
}

func match(catalog []Entry, image, name string) string {
	image, _, _ = strings.Cut(image, "@")
	path := strings.Split(image, "/")
	program, _, _ := strings.Cut(path[len(path)-1], ":")
	words := []string{simplify(program), simplify(name)}
	// Images such as "vaultwarden/server" have the name in front.
	if len(path) > 1 {
		words = append(words, simplify(path[len(path)-2]))
	}
	for _, word := range words {
		for _, entry := range catalog {
			if word != "" && entry.key == word {
				return entry.ID
			}
		}
	}
	// "immich-server" is a part of Immich. Short names would fit by accident.
	best := Entry{}
	for _, word := range words[:2] {
		for _, entry := range catalog {
			if len(entry.key) > 3 && len(entry.key) > len(best.key) && strings.HasPrefix(word, entry.key) {
				best = entry
			}
		}
	}
	return best.ID
}

// simplify ignores case, spaces and punctuation.
func simplify(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, text)
}

func (l *Library) entries(ctx context.Context) ([]Entry, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if time.Since(l.loaded) < catalogMaxAge {
		return l.catalog, nil
	}
	content, err := l.download(ctx, "index.json")
	if err == nil {
		var catalog []Entry
		if catalog, err = parseCatalog(content); err == nil {
			l.catalog, l.loaded = catalog, time.Now()
		}
	}
	if err != nil && l.catalog == nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	return l.catalog, nil
}

func parseCatalog(content []byte) ([]Entry, error) {
	var items []struct {
		Name, Reference, SVG, PNG, Light, Dark string
	}
	if err := json.Unmarshal(content, &items); err != nil {
		return nil, err
	}
	catalog := make([]Entry, 0, len(items))
	for _, item := range items {
		entry := Entry{ID: item.Reference, Name: item.Name, extension: "svg", key: simplify(item.Name)}
		if item.SVG != "Yes" {
			entry.extension = "png"
		}
		catalog = append(catalog, entry)
		// Single-colour versions for dark and light backgrounds.
		for suffix, available := range map[string]string{"light": item.Light, "dark": item.Dark} {
			if available == "Yes" {
				variant := entry
				variant.ID += "-" + suffix
				variant.Name += " (" + suffix + ")"
				variant.key += suffix
				catalog = append(catalog, variant)
			}
		}
	}
	return catalog, nil
}

// Icon returns a saved icon, or one from the collection.
func (l *Library) Icon(ctx context.Context, id string) (*store.Icon, error) {
	saved, err := l.store.Icon(id)
	if saved != nil || err != nil {
		return saved, err
	}
	if strings.HasPrefix(id, uploadPrefix) {
		return nil, ErrUnknown
	}
	catalog, err := l.entries(ctx)
	if err != nil {
		return nil, err
	}
	index := slices.IndexFunc(catalog, func(entry Entry) bool { return entry.ID == id })
	if index < 0 {
		return nil, ErrUnknown
	}
	extension := catalog[index].extension
	content, err := l.download(ctx, extension+"/"+id+"."+extension)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	mediaType, err := identify(content)
	if err != nil {
		return nil, err
	}
	return &store.Icon{MediaType: mediaType, Content: content}, nil
}

// Keep saves copies of the icons in use, so they work without the internet.
func (l *Library) Keep(ctx context.Context, ids []string) error {
	for _, id := range ids {
		if saved, err := l.store.Icon(id); err != nil {
			return err
		} else if saved != nil {
			continue
		}
		icon, err := l.Icon(ctx, id)
		if err != nil {
			return err
		}
		if err := l.store.SaveIcon(id, *icon); err != nil {
			return err
		}
	}
	return nil
}

// Clean removes icons that are no longer used.
func (l *Library) Clean() error {
	return l.store.DeleteUnusedIcons(unusedIconAge)
}

// Upload saves an image and returns its ID.
func (l *Library) Upload(content []byte) (string, error) {
	mediaType, err := identify(content)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(content)
	id := uploadPrefix + hex.EncodeToString(sum[:12])
	return id, l.store.SaveIcon(id, store.Icon{MediaType: mediaType, Content: content})
}

// identify looks at the content only, because names and headers can be wrong. It
// refuses images that could stop a browser.
func identify(content []byte) (string, error) {
	switch mediaType := http.DetectContentType(content); mediaType {
	case "image/png", "image/jpeg", "image/webp", "image/gif", "image/x-icon":
		return mediaType, weighPicture(content)
	}
	decoder := xml.NewDecoder(bytes.NewReader(content))
	for {
		token, err := decoder.Token()
		if err != nil {
			return "", ErrUnsupported
		}
		if element, ok := token.(xml.StartElement); ok {
			if element.Name.Local == "svg" {
				return "image/svg+xml", weighDrawing(content)
			}
			return "", ErrUnsupported
		}
	}
}

// download tries again after a short while, because the server sometimes
// refuses files that nobody has asked for recently.
func (l *Library) download(ctx context.Context, path string) ([]byte, error) {
	for attempt := 1; ; attempt++ {
		content, status, err := l.request(ctx, path)
		switch {
		case err != nil:
			return nil, err
		case status == http.StatusOK:
			return content, nil
		case status == http.StatusNotFound || attempt == downloadAttempts:
			return nil, fmt.Errorf("%s: %d %s", path, status, http.StatusText(status))
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(retryDelay):
		}
	}
}

func (l *Library) request(ctx context.Context, path string) (content []byte, status int, err error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, collection+path, nil)
	if err != nil {
		return nil, 0, err
	}
	response, err := l.http.Do(request)
	if err != nil {
		return nil, 0, err
	}
	defer response.Body.Close()
	content, err = io.ReadAll(io.LimitReader(response.Body, downloadLimit))
	return content, response.StatusCode, err
}
