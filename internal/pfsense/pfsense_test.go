package pfsense

import (
	"errors"
	"slices"
	"testing"

	"github.com/gosnmp/gosnmp"

	"github.com/Mati-l33t/magirack/internal/snmp"
	"github.com/Mati-l33t/magirack/internal/snmp/snmptest"
)

func startAgent(t *testing.T) (*snmptest.Agent, *snmp.Session) {
	t.Helper()
	agent, err := snmptest.Start("127.0.0.1:0", "secret")
	if err != nil {
		t.Fatal(err)
	}
	session, err := snmp.Open(t.Context(), snmp.Connection{Host: "127.0.0.1", Port: agent.Port(), Community: "secret"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		session.Close()
		agent.Close()
	})
	text := func(oid, value string) { agent.Set(oid, gosnmp.OctetString, value) }
	text(sysDescr, "pfSense gateway.home 2.8.1-RELEASE FreeBSD 15.0-CURRENT amd64")
	text(sysName, "gateway.home")
	for index, device := range []string{"igb0", "igb1", "lo0", "pflog0", "igb1.20"} {
		number := string(rune('1' + index))
		text(ifDescr+"."+number, device)
		agent.Set(ifOperStatus+"."+number, gosnmp.Integer, 1)
		agent.Set(ifHighSpeed+"."+number, gosnmp.Gauge32, uint(1000))
		agent.Set(ifHCIn+"."+number, gosnmp.Counter64, uint64(5_000_000_000_000+index))
		agent.Set(ifHCOut+"."+number, gosnmp.Counter64, uint64(100+index))
		text(pfName+"."+string(rune('5'-index)), device)
	}
	text(ifAlias+".1", "OUTSIDE")
	text(ifAlias+".2", "LAN")
	for address, index := range map[string]int{"198.51.100.7": 1, "192.0.2.1": 2, "127.0.0.1": 3, "10.20.0.1": 5} {
		agent.Set(addressInterface+"."+address, gosnmp.Integer, index)
	}
	for position, mac := range map[string]string{"2.192.0.2.1": "own", "2.192.0.2.10": "\x02\x00\x5e\x10\x00\x00", "2.192.0.2.9": "b", "2.192.0.2.12": "b", "1.198.51.100.1": "c"} {
		text(neighbourMAC+"."+position, mac)
	}
	agent.Set(processorLoad+".1", gosnmp.Integer, 10)
	agent.Set(processorLoad+".2", gosnmp.Integer, 30)
	agent.Set(hrSystemUptime, gosnmp.TimeTicks, uint32(360_000))
	agent.Set(pfStates, gosnmp.Gauge32, uint(1234))
	agent.Set(pfStatesLimit, gosnmp.Gauge32, uint(400_000))
	agent.Set(pfBlocked4+".5", gosnmp.Counter64, uint64(70))
	agent.Set(pfBlocked6+".5", gosnmp.Counter64, uint64(5))
	agent.Set(pfBlocked4+".4", gosnmp.Counter64, uint64(3))
	agent.Set(ifInErrors+".2", gosnmp.Counter32, uint(4))
	agent.Set(ifOutErrors+".2", gosnmp.Counter32, uint(2))
	agent.Set(pfNewStates, gosnmp.Counter64, uint64(900))
	for index, name := range []string{"kernel", "unbound", "dpinger", "dpinger", "sh"} {
		text(programName+"."+string(rune('1'+index)), name)
	}
	text(mountPoint+".1", "/")
	text(mountPoint+".2", "/dev")
	agent.Set(mountStorage+".1", gosnmp.Integer, 12)
	agent.Set(mountStorage+".2", gosnmp.Integer, 13)
	agent.Set(storageUnit+".12", gosnmp.Integer, 4096)
	agent.Set(storageSize+".12", gosnmp.Integer, 1000)
	agent.Set(storageUsed+".12", gosnmp.Integer, 250)
	agent.Set(memoryTotal, gosnmp.Integer, 8000)
	agent.Set(memoryFree, gosnmp.Integer, 5000)
	agent.Set(memoryReusable, gosnmp.Integer, 1000)
	return agent, session
}

func TestReading(t *testing.T) {
	agent, session := startAgent(t)
	if _, err := ReadLayout(session); !errors.Is(err, ErrModules) {
		t.Fatalf("error = %v, want ErrModules without the PF module", err)
	}
	agent.Set(pfRunning, gosnmp.Integer, 1)
	agent.Set(defaultRoute+".0.0.0.0.0.198.51.100.1", gosnmp.Integer, 1)

	layout, err := ReadLayout(session)
	if err != nil {
		t.Fatal(err)
	}
	if layout.Name != "gateway.home" || layout.Version != "2.8.1-RELEASE" || len(layout.Interfaces) != 3 {
		t.Fatalf("layout = %+v", layout)
	}
	first, second, third := layout.Interfaces[0], layout.Interfaces[1], layout.Interfaces[2]
	if first.Name != "OUTSIDE" || !first.Internet || !slices.Equal(first.Addresses, []string{"198.51.100.7"}) {
		t.Errorf("internet = %+v", first)
	}
	if second.Name != "LAN" || second.Internet || second.Neighbours != 2 || third.Name != "igb1.20" {
		t.Errorf("others = %+v %+v", second, third)
	}

	reading, err := Read(session, layout)
	if err != nil {
		t.Fatal(err)
	}
	if reading.Uptime != 3600 || *reading.Processor != 0.2 || reading.States != 1234 || reading.Blocked["igb0"] != 75 || reading.Blocked["igb1"] != 3 || *reading.NewStates != 900 {
		t.Errorf("reading = %+v", reading)
	}
	if reading.Traffic["igb0"] != (Traffic{5_000_000_000_000, 100}) || reading.Networks["igb0"] != (Network{Up: true, Speed: 1000}) {
		t.Errorf("traffic = %+v, networks = %+v", reading.Traffic, reading.Networks)
	}
	if reading.Networks["igb1"].Errors != 6 {
		t.Errorf("errors = %v, want 6", reading.Networks["igb1"].Errors)
	}
	if *reading.Memory != (Space{Used: 2000 * 1024, Total: 8000 * 1024}) || *layout.Disk != (Space{Used: 250 * 4096, Total: 1000 * 4096}) {
		t.Errorf("memory = %+v, disk = %+v", *reading.Memory, *layout.Disk)
	}
	if !slices.Equal(layout.Services, []string{"DNS resolver", "Gateway monitoring"}) {
		t.Errorf("services = %v", layout.Services)
	}
	if len(layout.Devices) != 3 || layout.Devices[0].Address != "192.0.2.9" || layout.Devices[1] != (Device{"192.0.2.10", "02:00:5e:10:00:00", "LAN"}) {
		t.Errorf("devices = %+v", layout.Devices)
	}
}

func TestInternetWithoutRoute(t *testing.T) {
	tests := map[string][]Interface{
		"by name":    {{Name: "LAN"}, {Name: "WAN_FIBER"}},
		"by address": {{Name: "a", Addresses: []string{"192.168.1.1"}}, {Name: "b", Addresses: []string{"203.0.113.9"}}},
	}
	for name, interfaces := range tests {
		if got := internet(interfaces, snmp.Values{}); got != 1 {
			t.Errorf("%s: got %d", name, got)
		}
	}
	if got := internet([]Interface{{Name: "LAN", Addresses: []string{"192.168.1.1"}}}, snmp.Values{}); got != -1 {
		t.Errorf("got %d without any internet", got)
	}
}
