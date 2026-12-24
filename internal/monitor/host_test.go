package monitor

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/Mati-l33t/magirack/internal/proxmox"
)

func decode[T any](t *testing.T, content string) T {
	t.Helper()
	var value T
	if err := json.Unmarshal([]byte(content), &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func TestServices(t *testing.T) {
	found := decode[[]proxmox.Service](t, `[
		{"service":"pveproxy","state":"running","active-state":"active","unit-state":"enabled"},
		{"service":"corosync","state":"dead","active-state":"inactive","unit-state":"enabled"},
		{"service":"syslog","state":"dead","active-state":"inactive","unit-state":"not-found"},
		{"service":"postfix","state":"exited","active-state":"active","unit-state":"enabled"},
		{"service":"smartd","state":"failed"}
	]`)
	want := []HostService{
		{Name: "smartd", State: "failed"}, {Name: "postfix", State: "running"},
		{Name: "pveproxy", State: "running"}, {Name: "corosync", State: "off"},
	}
	if got := services(found); !slices.Equal(got, want) {
		t.Errorf("got %+v", got)
	}
}

func TestInterfaces(t *testing.T) {
	found := decode[[]proxmox.Interface](t, `[
		{"iface":"enp3s0f0","type":"eth","active":1},
		{"iface":"vmbr0","type":"bridge","active":1,"cidr":"192.0.2.10/24","gateway":"192.0.2.1","bridge_ports":"enp3s0f0 enp3s0f1","comments":"main\n"}
	]`)
	got := interfaces(found)
	if len(got) != 2 || got[0].Name != "vmbr0" || got[1].Name != "enp3s0f0" {
		t.Fatalf("got %+v", got)
	}
	bridge := got[0]
	if !bridge.Active || !slices.Equal(bridge.Addresses, []string{"192.0.2.10/24"}) ||
		!slices.Equal(bridge.Ports, []string{"enp3s0f0", "enp3s0f1"}) || bridge.Comment != "main" {
		t.Errorf("bridge = %+v", bridge)
	}
}

func TestDevices(t *testing.T) {
	got := devices([]proxmox.Device{
		{ID: "3", Class: "0x088000", Name: "Peripheral"},
		{ID: "2", Class: "0x020000", Name: "Ethernet", Vendor: "Example"},
		{ID: "1", Class: "0x010400"},
	})
	want := []Device{
		{ID: "2", Kind: "Network", Name: "Ethernet", Vendor: "Example"},
		{ID: "1", Kind: "Storage", Name: "Unknown device"},
		{ID: "3", Kind: "Other", Name: "Peripheral"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %+v", got)
	}
}

func TestTaskStatus(t *testing.T) {
	ended := proxmox.Number{Value: 20, Valid: true}
	tests := map[string]proxmox.Task{
		"running": {},
		"ok":      {EndedAt: ended, Status: "OK"},
		"warning": {EndedAt: ended, Status: "WARNINGS: 2"},
		"failed":  {EndedAt: ended, Status: "command failed"},
	}
	for want, entry := range tests {
		if got := task(entry).Status; got != want {
			t.Errorf("status = %q, want %q", got, want)
		}
	}
}
