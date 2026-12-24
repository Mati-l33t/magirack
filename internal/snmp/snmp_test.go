package snmp

import "testing"

func TestParseAddress(t *testing.T) {
	tests := map[string]struct {
		host string
		port uint16
	}{
		" 192.0.2.1 ":     {"192.0.2.1", 161},
		"192.0.2.1:1161":  {"192.0.2.1", 1161},
		"2001:db8::1":     {"2001:db8::1", 161},
		"[2001:db8::1]:9": {"2001:db8::1", 9},
		"gateway.home":    {"gateway.home", 161},
	}
	for text, want := range tests {
		if host, port, err := ParseAddress(text); err != nil || host != want.host || port != want.port {
			t.Errorf("ParseAddress(%q) = %q, %d, %v", text, host, port, err)
		}
	}
	for _, text := range []string{"", "https://192.0.2.1", "a b", "192.0.2.1:0", "192.0.2.1:99999", "-x"} {
		if _, _, err := ParseAddress(text); err == nil {
			t.Errorf("ParseAddress(%q) has to fail", text)
		}
	}
}
