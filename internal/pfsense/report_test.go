package pfsense

import (
	"bytes"
	"compress/gzip"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func seal(t *testing.T, key, plain string) []byte {
	t.Helper()
	secret, err := base64.StdEncoding.DecodeString(key)
	if err != nil {
		t.Fatal(err)
	}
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
	return box.Seal(nonce, nonce, packed.Bytes(), nil)
}

func TestReport(t *testing.T) {
	key := NewReportKey()
	sealed := seal(t, key, `{"version":1,"sent":5,"log":[[1700000000000001,null,"dpinger","WAN: Clear"],[1700000000000002,3,"kernel","panic"]],"state":{"gateways":[{"name":"WAN","loss":0,"delay":null}],"ups":[{"name":"office","values":{}},{"name":"attic","values":{"ups.status":"OL"}}],"start":{"unclean":true},"problems":["vpn: missing"]}}`)
	report, err := OpenReport(key, sealed)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Log) != 2 || report.Log[0].Level != nil || *report.Log[1].Level != 3 || report.Log[1].Text != "panic" {
		t.Errorf("log: %+v", report.Log)
	}
	if gateway := report.State.Gateways[0]; gateway.Delay != nil || gateway.Loss == nil || report.State.Problems[0] != "vpn: missing" {
		t.Errorf("state: %+v", report.State)
	}
	if state := report.State; len(state.UPS) != 2 || state.UPS[1].Values["ups.status"] != "OL" || !state.Start.Unclean {
		t.Errorf("UPS: %+v", state)
	}
	sealed[20] ^= 1
	for name, broken := range map[string][]byte{"changed": sealed, "short": sealed[:5], "empty": nil} {
		if _, err := OpenReport(key, broken); !errors.Is(err, ErrReport) {
			t.Errorf("%s report: %v", name, err)
		}
	}
	if _, err := OpenReport(NewReportKey(), seal(t, key, "{}")); !errors.Is(err, ErrReport) {
		t.Errorf("another key: %v", err)
	}
}

// Programs before version 3 called every package enabled, also those that are turned off.
func TestPackagesOfOldReports(t *testing.T) {
	key := NewReportKey()
	for version, want := range map[int]bool{2: false, 3: true} {
		report, err := OpenReport(key, seal(t, key, fmt.Sprintf(`{"version":%d,"state":{"services":[{"name":"haproxy","enabled":true},{"name":"unbound","enabled":true},{"name":"ntpd"}]}}`, version)))
		if err != nil {
			t.Fatal(err)
		}
		services := report.State.Services
		if services[0].Enabled != want || !services[1].Enabled || services[2].Enabled {
			t.Errorf("version %d: %+v", version, services)
		}
	}
}

func TestSetupCommands(t *testing.T) {
	commands, err := SetupCommands("http://192.0.2.10:8420/", "secret")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(commands, "const ADDRESS = 'http://192.0.2.10:8420';") || !strings.Contains(commands, "const KEY = 'secret';") {
		t.Error("the address or the key is missing")
	}
	// The page of pfSense puts the commands between PHP tags.
	if strings.Contains(commands, "?>") || strings.Contains(commands, "{{") {
		t.Error("the commands would not run in pfSense")
	}
	for _, address := range []string{"", "192.0.2.10:8420", "ftp://192.0.2.10", "http://", "http://a'.b", "http://a/'; exec('x')", "http://user:pass@host", "http://host/?a=b"} {
		if _, err := SetupCommands(address, "secret"); !errors.Is(err, ErrReportAddress) {
			t.Errorf("%q was accepted", address)
		}
	}
}

func TestParsePacket(t *testing.T) {
	tests := map[string]Packet{
		"7,,,1000000103,em1,match,block,in,4,0x0,,241,54321,0,none,6,tcp,44,198.51.100.23,203.0.113.4,41000,23,0,S,1,,1024,,mss": {Blocked: true, Incoming: true, Device: "em1", Rule: "1000000103", Protocol: "tcp", Source: "198.51.100.23", Target: "203.0.113.4", SourcePort: 41000, TargetPort: 23},
		"error=x,9,,,1,em0,match,pass,out,4,0x0,,64,1,0,DF,1,icmp,84,192.0.2.4,1.1.1.1,request,1,2":                              {Device: "em0", Rule: "1", Protocol: "icmp", Source: "192.0.2.4", Target: "1.1.1.1"},
		"4,,,5,em0,match,block,in,6,0x00,0x00000,255,UDP,17,60,fe80::1,ff02::fb,5353,5353,60":                                    {Blocked: true, Incoming: true, Device: "em0", Rule: "5", Protocol: "udp", Source: "fe80::1", Target: "ff02::fb", SourcePort: 5353, TargetPort: 5353},
		"8,,,6,em0,match,block,in,6,0x00,0x00000,1,HOPOPT,0,36,fe80::1,ff02::16,PADN RTALERT(0x0000) ":                           {Blocked: true, Incoming: true, Device: "em0", Rule: "6", Protocol: "hopopt", Source: "fe80::1", Target: "ff02::16"},
	}
	for text, want := range tests {
		if got, ok := ParsePacket(text); !ok || got != want {
			t.Errorf("%s\n got %+v\nwant %+v", text, got, want)
		}
	}
	for _, text := range []string{"", "hello", "1,,,2,em0,match,rdr,in,4,0x0,,64,1,0,DF,6,tcp,60,a,b,1,2", "1,,,2,em0,match,block,in,4,0x0", "1,,,2,em0,match,block,in,9,,,,,,,,,,,,,"} {
		if packet, ok := ParsePacket(text); ok {
			t.Errorf("%q became %+v", text, packet)
		}
	}
}
