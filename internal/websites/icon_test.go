package websites

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
)

func TestFindIcons(t *testing.T) {
	page, _ := url.Parse("https://cloud.example.com/web/login?token=secret")
	for name, test := range map[string]struct {
		page string
		want []string
	}{
		"none":     {`<title>Cloud</title><link rel="stylesheet" href="a.css"><link rel="mask-icon" href="mask.svg">`, nil},
		"relative": {`<link rel="shortcut icon" href="icon.png">`, []string{"https://cloud.example.com/web/icon.png"}},
		"base":     {`<base href="/"><LINK REL=icon HREF=icon.png>`, []string{"https://cloud.example.com/icon.png"}},
		"best first": {`<link rel="icon" href="/16.png" sizes="16x16"><link rel="icon" href="/dark.svg" media="(prefers-color-scheme: dark)">
			<link rel="icon" href="/512.png" sizes="512x512"/><link rel="icon" type="image/svg+xml" href="/drawing"><link rel="icon" href="/192.png" sizes="96x96 192x192">
			<link rel="apple-touch-icon" href="/touch.png">`, []string{
			"https://cloud.example.com/touch.png", "https://cloud.example.com/drawing", "https://cloud.example.com/192.png",
			"https://cloud.example.com/512.png", "https://cloud.example.com/16.png", "https://cloud.example.com/dark.svg",
		}},
		"written oddly": {"<!-- <link rel=\"icon\" href=\"/old.png\"> --><link\n title='a > b' href='/a.png?x=1&amp;y=2'\n rel='icon' >", []string{"https://cloud.example.com/a.png?x=1&y=2"}},
		"elsewhere":     {`<link rel="icon" href="//cdn.example.net/a.png">`, []string{"https://cdn.example.net/a.png"}},
		"not the web":   {`<link rel="icon" href="file:///etc/passwd"><link rel="icon" href="javascript:alert(1)"><link rel="icon" href="">`, nil},
		"inside":        {`<link rel="icon" href="data:image/svg+xml,%3Csvg/%3E">`, []string{"data:image/svg+xml,%3Csvg/%3E"}},
	} {
		got := []string{}
		for _, link := range findIcons(test.page, page) {
			got = append(got, link.String())
		}
		if !slices.Equal(got, test.want) {
			t.Errorf("%s: %q, want %q", name, got, test.want)
		}
	}
}

func TestReadData(t *testing.T) {
	for text, want := range map[string]string{
		"image/svg+xml,%3Csvg/%3E": "<svg/>", "image/svg+xml;utf8,<svg a='#1'/>": "<svg a='#1'/>", "image/png;base64,aWNvbg==": "icon", "image/png;base64,aWNvbg%3D%3D": "icon", ",": "",
	} {
		if got, err := readData(text); err != nil || string(got) != want {
			t.Errorf("%s: %q, %v", text, got, err)
		}
	}
}

func TestIcon(t *testing.T) {
	page := func(text string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(text)) }
	}
	portal := httptest.NewServer(page("icon of the login page"))
	defer portal.Close()
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	defer server.Close()
	mux.HandleFunc("/named", page(`<link rel="icon" href="/named.png">`))
	mux.HandleFunc("/named.png", page("icon: named"))
	mux.HandleFunc("/second", page(`<link rel="apple-touch-icon" href="/missing.png"><link rel="icon" sizes="64x64" href="/named"><link rel="icon" href="/named.png">`))
	mux.HandleFunc("/plain", page("hello"))
	mux.HandleFunc("/large", page(`<link rel="icon" href="/large.png">`))
	mux.HandleFunc("/large.png", page("icon: "+strings.Repeat("x", largestIcon)))
	mux.Handle("/moved", http.RedirectHandler("/named", http.StatusFound))
	mux.HandleFunc("/refused", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`<link rel="icon" href="/named.png">`))
	})
	mux.HandleFunc("/protected", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, strings.Replace(portal.URL, "127.0.0.1", "localhost", 1)+"/?next="+url.QueryEscape("http://"+r.Host+r.URL.Path), http.StatusFound)
	})
	mux.HandleFunc("/favicon.ico", page("icon: usual"))

	save := func(content []byte) (string, error) {
		if !strings.HasPrefix(string(content), "icon") {
			return "", errors.New("not an icon")
		}
		return string(content), nil
	}
	for path, want := range map[string]string{
		"/named": "icon: named", "/second": "icon: named", "/plain": "icon: usual", "/large": "icon: usual", "/moved": "icon: named", "/refused": "icon: named", "/protected": "icon: usual",
	} {
		if got, err := Icon(t.Context(), server.URL+path, save); err != nil || got != want {
			t.Errorf("%s: %.40q, %v, want %q", path, got, err, want)
		}
	}
	if got, err := Icon(t.Context(), server.URL+"/named", func([]byte) (string, error) { return "", errNoIcon }); got != "" || !errors.Is(err, errNoIcon) {
		t.Errorf("without a usable icon: %q, %v", got, err)
	}
	server.Close()
	if got, err := Icon(t.Context(), server.URL+"/named?token=secret", save); err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("without an answer: %q, %v", got, err)
	}
}

// The first address belongs to the website of the owner, the others come from it.
func TestBorder(t *testing.T) {
	home := httptest.NewServer(http.NotFoundHandler())
	defer home.Close()
	address := home.Listener.Addr().String()
	for name, test := range map[string]struct {
		known, outside bool
		want           error
	}{
		"first": {}, "from home": {known: true}, "from the internet": {true, true, errInside},
	} {
		conn, err := (&border{known: test.known, outside: test.outside}).dial(t.Context(), "tcp", address)
		if !errors.Is(err, test.want) {
			t.Errorf("%s: %v, want %v", name, err, test.want)
		}
		if err == nil {
			conn.Close()
		}
	}
	for address, want := range map[string]bool{
		"8.8.8.8:443": true, "[2606:4700::1111]:443": true, "192.168.1.1:80": false, "10.1.2.3:80": false, "172.20.0.1:80": false, "100.100.1.1:80": false,
		"127.0.0.1:80": false, "[::1]:80": false, "169.254.169.254:80": false, "[fe80::1%eth0]:80": false, "[fd00::1]:80": false, "[::ffff:192.168.1.1]:80": false, "0.0.0.0:80": false, "": false,
	} {
		if got := isOutside(address); got != want {
			t.Errorf("%s: %v", address, got)
		}
	}
}
