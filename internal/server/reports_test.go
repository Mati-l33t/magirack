package server

import (
	"bytes"
	"compress/gzip"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Mati-l33t/magirack/internal/snmp"
)

// seal makes a report like the program on the firewall does.
func seal(t *testing.T, key, plain string) string {
	t.Helper()
	secret, _ := base64.StdEncoding.DecodeString(key)
	block, err := aes.NewCipher(secret)
	if err != nil {
		t.Fatal(err)
	}
	box, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	var packed bytes.Buffer
	writer := gzip.NewWriter(&packed)
	writer.Write([]byte(plain))
	writer.Close()
	nonce := []byte("twelve bytes")
	return string(box.Seal(nonce, nonce, packed.Bytes(), nil))
}

func TestFirewallReports(t *testing.T) {
	a := newApp(t)
	a.setUp()
	const setup, report = "/api/firewall/reports?address=http://192.0.2.10:8420", "/api/firewall/report"
	if response := a.send("GET", setup, ""); response.Code != http.StatusConflict {
		t.Errorf("without a firewall the commands answer %d", response.Code)
	}
	connection := snmp.Connection{Host: "127.0.0.1", Port: 1, Community: "x"}
	if err := a.store.SaveSetting(FirewallSetting, connection); err != nil {
		t.Fatal(err)
	}
	a.monitor.ConnectFirewall(&connection)

	var info reportInfo
	if err := json.Unmarshal(a.send("GET", setup, "").Body.Bytes(), &info); err != nil || info.Installed || info.Commands == "" {
		t.Fatalf("the commands are missing: %v %+v", err, info)
	}
	if response := a.send("GET", "/api/firewall/reports?address=nonsense", ""); response.Code != http.StatusBadRequest {
		t.Errorf("a wrong address answers %d", response.Code)
	}
	var key string
	if _, err := a.store.Setting(reportKeySetting, &key); err != nil {
		t.Fatal(err)
	}

	cookie := a.cookie
	a.cookie = nil
	now := time.Now()
	line := fmt.Sprintf(`[%d,null,"filterlog","7,,,103,em1,match,block,in,4,0x0,,241,1,0,none,6,tcp,44,198.51.100.23,203.0.113.4,41000,23,0,S"]`, now.UnixMicro())
	plain := fmt.Sprintf(`{"version":1,"sent":%d,"log":[%s],"state":{"rules":[{"id":"103","name":"Default deny"}],"interfaces":[{"device":"em1","name":"OUTSIDE"}]}}`, now.UnixMilli(), line)
	sealed := seal(t, key, plain)
	response := a.send("POST", report, sealed)
	if want := fmt.Sprintf("{\"known\":%d,\"stateless\":false}\n", now.UnixMicro()); response.Code != http.StatusOK || response.Body.String() != want {
		t.Fatalf("the report answers %d %s", response.Code, response.Body)
	}
	for name, body := range map[string]string{"repeated": sealed, "foreign": seal(t, "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=", plain), "empty": ""} {
		if response := a.send("POST", report, body); response.Code != http.StatusForbidden {
			t.Errorf("a %s report answers %d", name, response.Code)
		}
	}

	reading := &a.server.reportOrder.reading
	reading.begin("192.0.2.1")
	if response := a.send("POST", report, "x"); response.Code != http.StatusServiceUnavailable {
		t.Errorf("a second report at the same time answers %d", response.Code)
	}
	reading.end("192.0.2.1")
	for index := range reportsAtOnce {
		if !reading.begin(fmt.Sprintf("198.51.100.%d", index)) {
			t.Errorf("report %d is refused", index+1)
		}
	}
	if response := a.send("POST", report, "x"); response.Code != http.StatusServiceUnavailable {
		t.Errorf("with too many reports, another one answers %d", response.Code)
	}
	clear(reading.from)

	a.cookie = cookie
	for query, want := range map[string]int{"": 1, "?action=allowed": 0, "?search=outside": 1, "?search=deny": 1, "?search=198.51": 1, "?search=%25": 0, "?limit=-4&before=x": 1} {
		var entries []packetLine
		response := a.send("GET", "/api/firewall/packets"+query, "")
		if err := json.Unmarshal(response.Body.Bytes(), &entries); err != nil || len(entries) != want {
			t.Errorf("%q finds %d entries: %v %s", query, len(entries), err, response.Body)
		}
		if len(entries) == 1 && (entries[0].Network != "OUTSIDE" || entries[0].RuleName != "Default deny") {
			t.Errorf("names are missing: %+v", entries[0])
		}
	}

	if response := a.send("DELETE", "/api/firewall", ""); response.Code != http.StatusNoContent {
		t.Fatalf("disconnecting answers %d", response.Code)
	}
	if response := a.send("POST", report, seal(t, key, plain)); response.Code != http.StatusForbidden {
		t.Errorf("after disconnecting, a report answers %d", response.Code)
	}
	if response := a.send("GET", "/api/firewall/packets", ""); response.Body.String() != "[]\n" {
		t.Errorf("the log is still there: %s", response.Body)
	}
}

func TestOwnAddressInAContainer(t *testing.T) {
	request := httptest.NewRequest("GET", "http://192.0.2.10:8420/api/firewall/reports", nil)
	server := &Server{Isolated: true}
	if got := server.ownAddress(request, "192.0.2.1"); got != "http://192.0.2.10:8420" {
		t.Errorf("address = %q", got)
	}
	if got := server.firewallDevice().guess(); got != "" {
		t.Errorf("the network of the container was suggested: %q", got)
	}
}
