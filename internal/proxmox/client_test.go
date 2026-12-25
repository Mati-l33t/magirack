package proxmox

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/Mati-l33t/magirack/internal/certificate"
)

func connection(address, fingerprint string) Connection {
	return Connection{URL: address, TokenID: "magirack@pve!monitor", Secret: "secret", Fingerprint: fingerprint}
}

func startServer(t *testing.T, handler http.HandlerFunc) (address, fingerprint string) {
	t.Helper()
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	server.Config.ErrorLog = nil
	sum := sha256.Sum256(server.Certificate().Raw)
	return server.URL, hex.EncodeToString(sum[:])
}

func TestClientSendsTokenAndAcceptsPinnedCertificate(t *testing.T) {
	address, fingerprint := startServer(t, func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "PVEAPIToken=magirack@pve!monitor=secret" {
			t.Errorf("Authorization = %q", got)
		}
		if r.URL.Path != "/api2/json/cluster/status" {
			t.Errorf("path = %q", r.URL.Path)
		}
		w.Write([]byte(`{"data":[{"type":"cluster","name":"lab"},{"type":"node","name":"b","nodeid":2,"local":0,"online":0},{"type":"node","name":"a","nodeid":1,"ip":"192.0.2.10","local":1,"online":1}]}`))
	})
	client, err := New(connection(address, strings.ToUpper(fingerprint)))
	if err != nil {
		t.Fatal(err)
	}
	cluster, err := client.Cluster(t.Context())
	want := Cluster{Name: "lab", Nodes: []Node{{Name: "a", Address: "192.0.2.10", Online: true, Local: true}, {Name: "b"}}}
	if err != nil || !reflect.DeepEqual(cluster, want) {
		t.Fatalf("Cluster = %+v, %v", cluster, err)
	}
}

func TestClientRejectsOtherCertificates(t *testing.T) {
	address, fingerprint := startServer(t, func(http.ResponseWriter, *http.Request) {
		t.Error("the token was sent to a server with the wrong certificate")
	})
	wrong := strings.Repeat("00", sha256.Size)
	if wrong == fingerprint {
		t.Fatal("unexpected fingerprint")
	}
	client, err := New(connection(address, wrong))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Cluster(t.Context()); !errors.Is(err, certificate.ErrChanged) {
		t.Fatalf("error = %v, want ErrChanged", err)
	}

	unpinned, err := New(connection(address, ""))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := unpinned.Cluster(t.Context()); err == nil {
		t.Fatal("a self-signed certificate was accepted without a fingerprint")
	}
}

func TestClientReportsMissingPermission(t *testing.T) {
	for status, want := range map[int]error{401: ErrUnauthorized, 403: ErrForbidden} {
		address, fingerprint := startServer(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) })
		client, err := New(connection(address, fingerprint))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := client.Resources(t.Context()); !errors.Is(err, want) {
			t.Errorf("status %d: error = %v, want %v", status, err, want)
		}
	}
}

func TestNumber(t *testing.T) {
	var values struct{ A, B, C, D Number }
	if err := json.Unmarshal([]byte(`{"A":1.5,"B":"2","C":"N/A"}`), &values); err != nil {
		t.Fatal(err)
	}
	if values.A.Value != 1.5 || values.B.Value != 2 || values.C.Valid || values.D.Pointer() != nil {
		t.Errorf("values = %+v", values)
	}
}

func TestParseAddress(t *testing.T) {
	for text, want := range map[string]string{
		"192.0.2.10":              "https://192.0.2.10:8006",
		" pve.example ":           "https://pve.example:8006",
		"2001:db8::1":             "https://[2001:db8::1]:8006",
		"https://pve.example/":    "https://pve.example:8006",
		"https://pve.example:443": "https://pve.example:443",
		"http://pve.example":      "",
		"":                        "",
	} {
		got, err := ParseAddress(text)
		if got != want || (err == nil) != (want != "") {
			t.Errorf("ParseAddress(%q) = %q, %v, want %q", text, got, err, want)
		}
	}
}

func TestJournalLeavesOutPositions(t *testing.T) {
	address, fingerprint := startServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("lastentries") != "3" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		io.WriteString(w, `{"data":["s=abc;i=1","Dec 22 05:00:00 pve kernel: one","Dec 22 05:00:01 pve sshd[1]: two","s=abc;i=2"]}`)
	})
	client, err := New(connection(address, fingerprint))
	if err != nil {
		t.Fatal(err)
	}
	lines, err := client.Journal(t.Context(), "pve", 3)
	if err != nil || len(lines) != 2 || !strings.HasSuffix(lines[1], "two") {
		t.Fatalf("Journal = %q, %v", lines, err)
	}
}
