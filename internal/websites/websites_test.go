package websites

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	for text, want := range map[string][]string{
		" https://cloud.example.com/login#top ": {"https://cloud.example.com/login"},
		"http://192.0.2.10:8080":                {"http://192.0.2.10:8080"},
		"192.0.2.10:8080/web":                   {"https://192.0.2.10:8080/web", "http://192.0.2.10:8080/web"},
		"cloud":                                 {"https://cloud", "http://cloud"},
		"[2001:db8::1]:8080":                    {"https://[2001:db8::1]:8080", "http://[2001:db8::1]:8080"},
	} {
		if got, err := Parse(text); err != nil || !slices.Equal(got, want) {
			t.Errorf("%q: %q, %v", text, got, err)
		}
	}
	for _, text := range []string{"", "https://", "ftp://example.com", "file:///etc/passwd", "https://user:secret@example.com", "a b", "https://example.com/" + strings.Repeat("a", longestURL)} {
		if got, err := Parse(text); !errors.Is(err, ErrAddress) {
			t.Errorf("%q was accepted as %q", text, got)
		}
	}
}

func TestCompleteNames(t *testing.T) {
	for host, want := range map[string]string{
		"cloud.example.com": "cloud.example.com.", "cloud.example.com.": "cloud.example.com.", "nas": "nas", "192.0.2.10": "192.0.2.10", "2001:db8::1.2.3.4": "2001:db8::1.2.3.4",
	} {
		if got := complete(host); got != want {
			t.Errorf("%s: %s, want %s", host, got, want)
		}
	}
}

func TestShownHidesSecrets(t *testing.T) {
	if got := (Site{URL: "https://example.com/feed?token=secret"}).Shown(); got != "https://example.com/feed" {
		t.Error(got)
	}
}

func TestCheck(t *testing.T) {
	mux := http.NewServeMux()
	for path, status := range map[string]int{"/fine": 200, "/login": 401, "/closed": 403, "/missing": 404, "/broken": 502} {
		mux.HandleFunc(path, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) })
	}
	mux.Handle("/moved", http.RedirectHandler("/fine", http.StatusFound))
	mux.Handle("/circle", http.RedirectHandler("/circle", http.StatusFound))
	server := httptest.NewServer(mux)
	defer server.Close()

	for path, want := range map[string]string{
		"/fine": "", "/moved": "", "/login": "", "/closed": "", "/missing": "Error 404", "/broken": "Error 502", "/circle": "Too many redirects",
	} {
		answer, err := Check(t.Context(), server.URL+path+"?token=secret")
		switch {
		case want == "" && (err != nil || answer.Delay <= 0 || answer.Certificate != nil):
			t.Errorf("%s: %+v, %v", path, answer, err)
		case want != "" && (err == nil || Reason(err) != want):
			t.Errorf("%s: %v, want %s", path, err, want)
		case err != nil && strings.Contains(err.Error(), "secret"):
			t.Errorf("%s: the error has the whole address: %v", path, err)
		}
	}
}

func TestReasons(t *testing.T) {
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := free.Addr().String()
	free.Close()
	plain := httptest.NewServer(http.NotFoundHandler())
	defer plain.Close()
	release := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	defer slow.Close()
	defer close(release)

	for address, want := range map[string]string{
		"http://" + address: "Connection refused",
		strings.Replace(plain.URL, "http:", "https:", 1): "No secure connection",
		slow.URL: "No answer",
	} {
		ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
		if _, err := Check(ctx, address); err == nil || Reason(err) != want {
			t.Errorf("%s: %v, want %s", address, err, want)
		}
		cancel()
	}
	if got := Reason(&net.DNSError{IsNotFound: true}); got != "Unknown name" {
		t.Error(got)
	}
}

// secured starts a website with a certificate of its own that ends after some time.
func secured(t *testing.T, handler http.Handler, ends time.Time) *httptest.Server {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: ends.Add(-90 * 24 * time.Hour), NotAfter: ends, IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)}}
	raw, err := x509.CreateCertificate(rand.Reader, &template, &template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(handler)
	server.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{raw}, PrivateKey: key}}}
	server.StartTLS()
	t.Cleanup(server.Close)
	return server
}

func TestCertificates(t *testing.T) {
	fine := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	over, soon := time.Now().Add(-time.Hour).Truncate(time.Second), time.Now().Add(48*time.Hour).Truncate(time.Second)
	expired := secured(t, fine, over)
	start := secured(t, http.RedirectHandler(expired.URL, http.StatusFound), soon)
	for address, want := range map[string]time.Time{expired.URL: over, start.URL: over, secured(t, fine, soon).URL: soon} {
		answer, err := Check(t.Context(), address)
		if err != nil {
			t.Fatal(err)
		}
		if got := answer.Certificate; got == nil || !got.Ends.Equal(want) || got.Trusted {
			t.Errorf("%s: %+v, want the end at %s", address, got, want)
		}
	}
}

// An address without a scheme can belong to a website without encryption.
func TestFind(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer server.Close()
	addresses, err := Parse(server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	if found, _, err := Find(t.Context(), addresses); err != nil || found != server.URL {
		t.Errorf("found %q, %v", found, err)
	}
	server.Close()
	if _, _, err := Find(t.Context(), addresses); err == nil || Reason(err) != "Connection refused" {
		t.Errorf("closed: %v", err)
	}
}

func TestCheckStopsAtTheBorder(t *testing.T) {
	opened := []string{}
	website := secured(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		opened = append(opened, r.URL.Path)
		http.Redirect(w, r, "/device", http.StatusFound)
	}), time.Now().Add(time.Hour))
	first := true
	answer, err := check(t.Context(), website.URL, func(ctx context.Context, network, address string) (net.Conn, error) {
		if !first {
			return nil, &net.OpError{Op: "dial", Err: errInside}
		}
		first = false
		return dial(ctx, network, address)
	})
	// Another website can only send MagiRack there, so the first one works.
	if err != nil || answer.Certificate == nil || !slices.Equal(opened, []string{"/"}) {
		t.Errorf("%+v, %v, opened %q", answer, err, opened)
	}
}
