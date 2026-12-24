package icons

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

const index = `[
	{"Name":"Jellyfin","Reference":"jellyfin","SVG":"Yes","PNG":"Yes","Light":"No","Dark":"No"},
	{"Name":"Jellyfin Vue","Reference":"jellyfin-vue","SVG":"No","PNG":"Yes","Light":"No","Dark":"No"},
	{"Name":"GitHub","Reference":"github","SVG":"Yes","PNG":"Yes","Light":"Yes","Dark":"No"},
	{"Name":"Pi-hole","Reference":"pi-hole","SVG":"Yes","PNG":"Yes","Light":"No","Dark":"No"}
]`

func TestSearch(t *testing.T) {
	catalog, err := parseCatalog([]byte(index))
	if err != nil {
		t.Fatal(err)
	}
	for query, want := range map[string]string{
		"jellyfin":    "jellyfin",
		"jellyfin v":  "jellyfin-vue",
		"PIHOLE":      "pi-hole",
		"pihole-main": "pi-hole",
		"github li":   "github-light",
	} {
		found := search(catalog, query)
		if len(found) == 0 || found[0].ID != want {
			t.Errorf("search(%q) = %+v, want %q first", query, found, want)
		}
	}
	if found := search(catalog, "nothing like this"); len(found) != 0 {
		t.Errorf("found = %+v", found)
	}
}

type answers []int

func (a *answers) RoundTrip(*http.Request) (*http.Response, error) {
	status := (*a)[0]
	*a = (*a)[1:]
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader("content"))}, nil
}

func TestDownloadTriesAgain(t *testing.T) {
	tests := map[string]struct {
		answers answers
		works   bool
		unused  int
	}{
		"refused once":   {answers{403, 200}, true, 0},
		"always refused": {answers{403, 503, 403, 200}, false, 1},
		"missing":        {answers{404, 200}, false, 1},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			library := &Library{http: &http.Client{Transport: &test.answers}}
			content, err := library.download(t.Context(), "svg/example.svg")
			if works := err == nil && string(content) == "content"; works != test.works || len(test.answers) != test.unused {
				t.Errorf("got %q, %v with %d answers left", content, err, len(test.answers))
			}
		})
	}
}

func TestMatch(t *testing.T) {
	catalog := []Entry{}
	for _, id := range []string{"immich", "home-assistant", "vaultwarden", "nginx", "nginx-proxy-manager", "portainer", "jellyfin", "db"} {
		catalog = append(catalog, Entry{ID: id, key: simplify(id)})
	}
	tests := []struct{ image, name, want string }{
		{"lscr.io/linuxserver/jellyfin:latest", "media", "jellyfin"},
		{"ghcr.io/immich-app/immich-server:release", "immich_server", "immich"},
		{"vaultwarden/server@sha256:abc", "passwords", "vaultwarden"},
		{"jc21/nginx-proxy-manager:2", "proxy", "nginx-proxy-manager"},
		{"portainer/portainer-ce", "portainer", "portainer"},
		{"example/homeassistant", "ha", "home-assistant"},
		{"dbx", "x", ""},
	}
	for _, test := range tests {
		if got := match(catalog, test.image, test.name); got != test.want {
			t.Errorf("match(%q, %q) = %q, want %q", test.image, test.name, got, test.want)
		}
	}
}
