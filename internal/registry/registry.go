// Package registry asks container registries about images. It never logs in, so
// it only sees what everybody can pull.
package registry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	dockerHub = "registry-1.docker.io"

	requestTimeout = 20 * time.Second
	largestAnswer  = 8 << 20
	// tokenLife is shorter than what the registries grant.
	tokenLife = 3 * time.Minute
	// mostPages keeps an image with countless tags from being read forever.
	mostPages     = 20
	mostRedirects = 5
	pageSize      = 1000
)

var (
	// ErrPrivate means that the registry wants a login, or does not know the image.
	ErrPrivate = errors.New("the image is private or no longer there")
	// ErrBusy means that the registry has had enough requests for now.
	ErrBusy = errors.New("the registry asks to wait")

	hosts        = regexp.MustCompile(`^[A-Za-z0-9.-]+(?::\d+)?$`)
	repositories = regexp.MustCompile(`^[a-z0-9]+(?:[._/-]+[a-z0-9]+)*$`)
	tags         = regexp.MustCompile(`^\w[\w.-]{0,127}$`)
	digests      = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	challenges   = regexp.MustCompile(`(\w+)="([^"]*)"`)
)

// indexes and manifests are the kinds of descriptions of an image. An index
// lists one manifest for each kind of processor.
var (
	indexes   = []string{"application/vnd.oci.image.index.v1+json", "application/vnd.docker.distribution.manifest.list.v2+json"}
	manifests = []string{"application/vnd.oci.image.manifest.v1+json", "application/vnd.docker.distribution.manifest.v2+json"}
)

// Reference is the full name of an image.
type Reference struct {
	Host       string
	Repository string
	Tag        string
}

// Parse reads the name of an image as Docker writes it. It returns false for
// images that cannot have a newer version: those without a name, those that are
// fixed to a digest, and those that were built on the same computer.
func Parse(image string) (Reference, bool) {
	if image == "" || strings.Contains(image, "@") || strings.HasPrefix(image, "sha256:") {
		return Reference{}, false
	}
	result := Reference{Host: dockerHub, Repository: image, Tag: "latest"}
	if colon := strings.LastIndex(image, ":"); colon > strings.LastIndex(image, "/") {
		result.Repository, result.Tag = image[:colon], image[colon+1:]
	}
	if host, rest, found := strings.Cut(result.Repository, "/"); found && (strings.ContainsAny(host, ".:") || host == "localhost") {
		result.Host, result.Repository = host, rest
	}
	switch result.Host {
	case "localhost":
		return Reference{}, false
	case "docker.io", "index.docker.io":
		result.Host = dockerHub
	}
	if result.Host == dockerHub && !strings.Contains(result.Repository, "/") {
		result.Repository = "library/" + result.Repository
	}
	return result, hosts.MatchString(result.Host) && repositories.MatchString(result.Repository) && tags.MatchString(result.Tag)
}

// Image is what a registry knows about one version of an image.
type Image struct {
	Labels map[string]string
	// Created is a Unix time, or zero.
	Created int64
}

type Client struct {
	http *http.Client

	mu     sync.Mutex
	tokens map[string]token
}

type token struct {
	value string
	until time.Time
}

func NewClient() *Client {
	return &Client{http: &http.Client{Timeout: requestTimeout, CheckRedirect: checkRedirect}, tokens: map[string]token{}}
}

// checkRedirect keeps answers encrypted. Many registries send their files from another server.
func checkRedirect(next *http.Request, before []*http.Request) error {
	if next.URL.Scheme != "https" || len(before) >= mostRedirects {
		return errors.New("the registry leads to another place")
	}
	return nil
}

// Digest returns what a tag stands for right now. Registries do not count it as a download.
func (c *Client) Digest(ctx context.Context, image Reference) (string, error) {
	response, err := c.get(ctx, http.MethodHead, image, "manifests/"+image.Tag, append(indexes, manifests...)...)
	if err != nil {
		return "", err
	}
	response.Body.Close()
	digest := response.Header.Get("Docker-Content-Digest")
	if !digests.MatchString(digest) {
		return "", errors.New("the registry does not tell the digest")
	}
	return digest, nil
}

type descriptor struct {
	Digest   string `json:"digest"`
	Platform struct {
		Architecture string `json:"architecture"`
		OS           string `json:"os"`
	} `json:"platform"`
}

// Describe reads the labels of an image for a kind of processor, such as "amd64".
func (c *Client) Describe(ctx context.Context, image Reference, digest, architecture string) (Image, error) {
	var manifest struct {
		Manifests []descriptor `json:"manifests"`
		Config    descriptor   `json:"config"`
	}
	if err := c.read(ctx, image, "manifests/"+digest, &manifest, append(indexes, manifests...)...); err != nil {
		return Image{}, err
	}
	if len(manifest.Manifests) > 0 {
		chosen := ""
		for _, entry := range manifest.Manifests {
			if entry.Platform.OS == "linux" && entry.Platform.Architecture == architecture {
				chosen = entry.Digest
				break
			}
		}
		if !digests.MatchString(chosen) {
			return Image{}, fmt.Errorf("there is no image for %q", architecture)
		}
		if err := c.read(ctx, image, "manifests/"+chosen, &manifest, manifests...); err != nil {
			return Image{}, err
		}
	}
	if !digests.MatchString(manifest.Config.Digest) {
		return Image{}, errors.New("the image has no description")
	}
	var config struct {
		Created time.Time `json:"created"`
		Config  struct {
			Labels map[string]string `json:"Labels"`
		} `json:"config"`
	}
	if err := c.read(ctx, image, "blobs/"+manifest.Config.Digest, &config); err != nil {
		return Image{}, err
	}
	result := Image{Labels: config.Config.Labels}
	// Some builders write a date long ago, so that equal images stay equal.
	if config.Created.Year() > 2000 {
		result.Created = config.Created.Unix()
	}
	return result, nil
}

// Tags lists all tags of an image.
func (c *Client) Tags(ctx context.Context, image Reference) ([]string, error) {
	var list []string
	last := ""
	for range mostPages {
		var page struct {
			Tags []string `json:"tags"`
		}
		query := url.Values{"n": {fmt.Sprint(pageSize)}}
		if last != "" {
			query.Set("last", last)
		}
		response, err := c.get(ctx, http.MethodGet, image, "tags/list?"+query.Encode())
		if err != nil {
			return nil, err
		}
		more := response.Header.Get("Link") != ""
		if err := decode(response, &page); err != nil {
			return nil, err
		}
		list = append(list, page.Tags...)
		if !more || len(page.Tags) == 0 || page.Tags[len(page.Tags)-1] == last {
			break
		}
		last = page.Tags[len(page.Tags)-1]
	}
	return list, nil
}

func (c *Client) read(ctx context.Context, image Reference, path string, value any, accept ...string) error {
	response, err := c.get(ctx, http.MethodGet, image, path, accept...)
	if err != nil {
		return err
	}
	return decode(response, value)
}

func decode(response *http.Response, value any) error {
	defer response.Body.Close()
	return json.NewDecoder(io.LimitReader(response.Body, largestAnswer)).Decode(value)
}

// get returns a good answer, or an error. Registries want a token even from
// those without an account, and tell in the first answer where to get it.
func (c *Client) get(ctx context.Context, method string, image Reference, path string, accept ...string) (*http.Response, error) {
	send := func(token string) (*http.Response, error) {
		request, err := http.NewRequestWithContext(ctx, method, "https://"+image.Host+"/v2/"+image.Repository+"/"+path, nil)
		if err != nil {
			return nil, err
		}
		request.Header.Set("User-Agent", "MagiRack")
		if len(accept) > 0 {
			request.Header.Set("Accept", strings.Join(accept, ", "))
		}
		if token != "" {
			request.Header.Set("Authorization", "Bearer "+token)
		}
		return c.http.Do(request)
	}
	key := image.Host + "/" + image.Repository
	response, err := send(c.known(key))
	if err != nil {
		return nil, err
	}
	if response.StatusCode == http.StatusUnauthorized {
		challenge := response.Header.Get("WWW-Authenticate")
		response.Body.Close()
		token, err := c.authorize(ctx, key, image, challenge)
		if err != nil {
			return nil, err
		}
		if response, err = send(token); err != nil {
			return nil, err
		}
	}
	if response.StatusCode == http.StatusOK {
		return response, nil
	}
	response.Body.Close()
	return nil, refusal(response.StatusCode)
}

func refusal(status int) error {
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound:
		return ErrPrivate
	case http.StatusTooManyRequests:
		return ErrBusy
	default:
		return fmt.Errorf("the registry answers with error %d", status)
	}
}

func (c *Client) known(key string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if known := c.tokens[key]; time.Now().Before(known.until) {
		return known.value
	}
	return ""
}

// authorize gets a token for everybody.
func (c *Client) authorize(ctx context.Context, key string, image Reference, challenge string) (string, error) {
	if !strings.HasPrefix(strings.ToLower(challenge), "bearer ") {
		return "", ErrPrivate
	}
	fields := map[string]string{}
	for _, match := range challenges.FindAllStringSubmatch(challenge, -1) {
		fields[strings.ToLower(match[1])] = match[2]
	}
	realm, err := url.Parse(fields["realm"])
	if err != nil || realm.Scheme != "https" || realm.Host == "" {
		return "", ErrPrivate
	}
	query := realm.Query()
	query.Set("scope", "repository:"+image.Repository+":pull")
	if fields["service"] != "" {
		query.Set("service", fields["service"])
	}
	realm.RawQuery = query.Encode()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, realm.String(), nil)
	if err != nil {
		return "", err
	}
	request.Header.Set("User-Agent", "MagiRack")
	response, err := c.http.Do(request)
	if err != nil {
		return "", err
	}
	if response.StatusCode != http.StatusOK {
		response.Body.Close()
		return "", refusal(response.StatusCode)
	}
	var answer struct {
		Token       string `json:"token"`
		AccessToken string `json:"access_token"`
	}
	if err := decode(response, &answer); err != nil {
		return "", err
	}
	value := answer.Token
	if value == "" {
		value = answer.AccessToken
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.tokens[key] = token{value, time.Now().Add(tokenLife)}
	return value, nil
}
