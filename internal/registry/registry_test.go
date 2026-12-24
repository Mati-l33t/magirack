package registry

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	for image, want := range map[string]string{
		"postgres":                                   "registry-1.docker.io library/postgres latest",
		"portainer/portainer-ce:2.21.4":              "registry-1.docker.io portainer/portainer-ce 2.21.4",
		"docker.io/library/redis:7":                  "registry-1.docker.io library/redis 7",
		"ghcr.io/owner/app:stable":                   "ghcr.io owner/app stable",
		"registry.example.org:5000/team/app":         "registry.example.org:5000 team/app latest",
		"localhost/own:1":                            "",
		"sha256:0123":                                "",
		"redis@sha256:" + strings.Repeat("0", 64):    "",
		"ghcr.io/owner/app/../../../token?x=1:hello": "",
		"example.org?x=1.2/app":                      "",
		"user:pass.word#/app":                        "",
		"":                                           "",
	} {
		got, valid := Parse(image)
		if text := got.Host + " " + got.Repository + " " + got.Tag; valid != (want != "") || valid && text != want {
			t.Errorf("%q = %q, %v, want %q", image, text, valid, want)
		}
	}
}

func TestNewest(t *testing.T) {
	tags := []string{"latest", "2.9.1", "2.21.4", "2.21", "3", "3.0.0-rc1", "2.30.0-alpine", "v2.99.0", "2.21.10", "2.22.0.1", "20260101"}
	for tag, want := range map[string]string{
		"2.21.4": "2.21.10", "2.21.10": "", "2.21": "", "latest": "", "2.21.0-alpine": "2.30.0-alpine", "v1.0.0": "v2.99.0", "2.22.0.0": "2.22.0.1",
	} {
		if got := Newest(tag, tags); got != want {
			t.Errorf("%s: %q, want %q", tag, got, want)
		}
	}
}

func TestVersions(t *testing.T) {
	got := Versions([]string{"latest", "2.9.1", "2.21.4", "2.21", "3.0.0-rc", "v2.30.0", "2.21.10"})
	if !slices.Equal(got, []string{"v2.30.0", "2.21.10", "2.21.4", "2.9.1"}) {
		t.Errorf("versions = %q", got)
	}
}

func TestVersionOf(t *testing.T) {
	for _, test := range []struct{ version, base, old, want string }{
		{"v2.21.4", "", "", "2.21.4"}, {"latest", "", "", ""}, {"main", "", "1.2", ""}, {"", "", "1.2", "1.2"},
		{"24.04", "ubuntu", "", ""}, {"24.04", "", "", "24.04"}, {"5.1.2-ls380", "ubuntu", "", "5.1.2"}, {"5.3.1_v2.1.3-ls495", "", "", "5.3.1"}, {"10.10.7ubu2404-ls60", "", "", "10.10.7"},
		{"a1b2c3d4e5f6a7b8c9d0a1b2c3d4e5f6a7b8c9d0", "", "", ""}, {"2026.12.1", "", "", "2026.12.1"}, {"20261224", "", "", "20261224"}, {"1234567", "", "", ""},
	} {
		got := VersionOf(map[string]string{labelVersion: test.version, labelBase: test.base, labelOld: test.old})
		if got != test.want {
			t.Errorf("%+v: %q", test, got)
		}
	}
	for source, want := range map[string]string{
		"https://github.com/owner/app.git": "https://github.com/owner/app/releases", "https://github.com/owner/app": "https://github.com/owner/app/releases",
		"https://evil.example/https://github.com/a/b": "", "javascript:alert(1)": "", "": "",
	} {
		if got := NotesOf(map[string]string{labelSource: source}); got != want {
			t.Errorf("%q: %q, want %q", source, got, want)
		}
	}
}

func digest(letter string) string { return "sha256:" + strings.Repeat(letter, 64) }

// fakeRegistry wants a token, has one image for two processors and three pages of tags.
func fakeRegistry(t *testing.T) (*Client, Reference) {
	mux := http.NewServeMux()
	server := httptest.NewTLSServer(mux)
	t.Cleanup(server.Close)
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("scope") != "repository:owner/app:pull" || r.URL.Query().Get("service") != "test" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		fmt.Fprint(w, `{"token":"open"}`)
	})
	guarded := func(pattern string, answer http.HandlerFunc) {
		mux.HandleFunc("/v2/owner/app/"+pattern, func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer open" {
				w.Header().Set("WWW-Authenticate", `Bearer realm="`+server.URL+`/token",service="test",scope="x"`)
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			answer(w, r)
		})
	}
	guarded("manifests/latest", func(w http.ResponseWriter, _ *http.Request) { w.Header().Set("Docker-Content-Digest", digest("a")) })
	guarded("manifests/busy", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTooManyRequests) })
	guarded("manifests/"+digest("a"), func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `{"manifests":[{"digest":%q,"platform":{"architecture":"arm64","os":"linux"}},{"digest":%q,"platform":{"architecture":"amd64","os":"linux"}}]}`, digest("b"), digest("c"))
	})
	guarded("manifests/"+digest("c"), func(w http.ResponseWriter, _ *http.Request) { fmt.Fprintf(w, `{"config":{"digest":%q}}`, digest("d")) })
	guarded("blobs/"+digest("d"), func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"created":"2026-12-01T10:00:00Z","config":{"Labels":{"org.opencontainers.image.version":"v1.3.0"}}}`)
	})
	guarded("tags/list", func(w http.ResponseWriter, r *http.Request) {
		pages := map[string]string{"": `"1.0.0","1.1.0"`, "1.1.0": `"1.2.0"`, "1.2.0": `"latest"`}
		last := r.URL.Query().Get("last")
		if last != "1.2.0" {
			w.Header().Set("Link", `</v2/owner/app/tags/list>; rel="next"`)
		}
		fmt.Fprintf(w, `{"tags":[%s]}`, pages[last])
	})
	client := NewClient()
	client.http = server.Client()
	return client, Reference{strings.TrimPrefix(server.URL, "https://"), "owner/app", "latest"}
}

func TestClient(t *testing.T) {
	client, image := fakeRegistry(t)
	ctx := context.Background()
	if got, err := client.Digest(ctx, image); err != nil || got != digest("a") {
		t.Errorf("digest = %q, %v", got, err)
	}
	got, err := client.Describe(ctx, image, digest("a"), "amd64")
	if err != nil || VersionOf(got.Labels) != "1.3.0" || got.Created != 1796119200 {
		t.Errorf("image = %+v, %v", got, err)
	}
	if _, err := client.Describe(ctx, image, digest("a"), "riscv64"); err == nil {
		t.Error("an image for another processor was accepted")
	}
	if tags, err := client.Tags(ctx, image); err != nil || !slices.Equal(tags, []string{"1.0.0", "1.1.0", "1.2.0", "latest"}) {
		t.Errorf("tags = %q, %v", tags, err)
	}
	image.Tag = "busy"
	if _, err := client.Digest(ctx, image); !errors.Is(err, ErrBusy) {
		t.Errorf("busy: %v", err)
	}
	image.Repository = "owner/private"
	if _, err := client.Digest(ctx, image); !errors.Is(err, ErrPrivate) {
		t.Errorf("private: %v", err)
	}
}

func TestRedirects(t *testing.T) {
	plain := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("an answer was read without encryption") }))
	defer plain.Close()
	server := httptest.NewTLSServer(http.RedirectHandler(plain.URL, http.StatusTemporaryRedirect))
	defer server.Close()
	client := NewClient()
	client.http.Transport = server.Client().Transport
	if _, err := client.Digest(context.Background(), Reference{strings.TrimPrefix(server.URL, "https://"), "owner/app", "latest"}); err == nil {
		t.Error("a redirect to a place without encryption was followed")
	}
}
