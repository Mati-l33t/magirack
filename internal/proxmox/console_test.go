package proxmox

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Mati-l33t/magirack/internal/certificate"
)

func TestConsoleKeepsItsToken(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		t.Errorf("another address got a request with the token %q", r.Header.Get("Authorization"))
	}))
	defer other.Close()
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/termproxy") {
			io.WriteString(w, `{"data":{"user":"u","ticket":"t","port":5900}}`)
			return
		}
		http.Redirect(w, r, other.URL, http.StatusFound)
	}))
	defer server.Close()
	connection := Connection{URL: server.URL, TokenID: "magirack@pve!monitor", Secret: "a", Fingerprint: certificate.Fingerprint(server.Certificate())}
	consoles, err := NewConsoles(connection, Token{ID: "magirack-control@pve!console", Secret: "b"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := consoles.OpenTerminal(t.Context(), "pve", KindLXC, 100); err == nil {
		t.Error("the console opened")
	}
}
