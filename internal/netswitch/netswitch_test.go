package netswitch

import (
	"errors"
	"fmt"
	"testing"

	"github.com/gosnmp/gosnmp"

	"github.com/Mati-l33t/magirack/internal/snmp"
	"github.com/Mati-l33t/magirack/internal/snmp/snmptest"
)

func start(t *testing.T) (*snmptest.Agent, *snmp.Session) {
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
	return agent, session
}

// fill simulates 24 copper and 2 fiber ports, a group of ports and a virtual network.
func fill(agent *snmptest.Agent) {
	text := func(oid, value string) { agent.Set(oid, gosnmp.OctetString, value) }
	number := func(oid string, value int) { agent.Set(oid, gosnmp.Integer, value) }
	text(sysDescr, "GS1900-24HP\nsecond line")
	text(sysName, "rack-switch")
	agent.Set(sysUpTime, gosnmp.TimeTicks, uint32(360_000))
	for port := 1; port <= 26; port++ {
		index := fmt.Sprint(port)
		number(bridgePort+"."+index, port)
		number(ifType+"."+index, 6)
		text(ifDescr+"."+index, "GigabitEthernet"+index)
		text(ifAlias+"."+index, "Port "+index)
		number(ifOperStatus+"."+index, 2-port%2)
		agent.Set(ifHighSpeed+"."+index, gosnmp.Gauge32, uint(1000))
		agent.Set(ifHCIn+"."+index, gosnmp.Counter64, uint64(5_000_000_000_000+port))
		agent.Set(ifHCOut+"."+index, gosnmp.Counter64, uint64(port))
	}
	number(bridgePort+".27", 1001)
	number(ifType+".1001", 6)
	text(ifDescr+".1001", "LAG1")
	number(ifType+".2001", 53)
	text(ifDescr+".2001", "vlan 1")
}

func TestLayout(t *testing.T) {
	agent, session := start(t)
	if _, err := ReadLayout(session); !errors.Is(err, ErrPorts) {
		t.Fatalf("error = %v, want ErrPorts", err)
	}
	fill(agent)
	agent.Set(ifAlias+".3", gosnmp.OctetString, "Living room")
	agent.Set(neighbourName+".0.5.1", gosnmp.OctetString, "access-point")
	agent.Set(neighbourName+".0.99.1", gosnmp.OctetString, "nowhere")
	for index, port := range map[string]int{"1.2.0.0.0.0.17": 9, "20.2.0.0.0.0.17": 9, "1.2.0.0.0.0.34": 9, "1.2.0.0.0.0.51": 0, "1.2.0.0.0.300.1": 9, "7": 9} {
		agent.Set(macPortByVLAN+"."+index, gosnmp.Integer, port)
	}

	layout, err := ReadLayout(session)
	if err != nil {
		t.Fatal(err)
	}
	if layout.Model != "GS1900-24HP" || layout.Name != "rack-switch" || len(layout.Ports) != 26 {
		t.Fatalf("layout = %q %q with %d ports", layout.Model, layout.Name, len(layout.Ports))
	}
	if layout.Ports[23].Fiber || !layout.Ports[24].Fiber || layout.Ports[25].Number != 26 {
		t.Errorf("last ports = %+v", layout.Ports[23:])
	}
	if layout.Ports[0].Name != "" || layout.Ports[2].Name != "Living room" || layout.Ports[4].Neighbour != "access-point" {
		t.Errorf("names = %+v", layout.Ports[:5])
	}
	if devices := layout.Ports[8].Devices; fmt.Sprint(devices) != "[020000000011 020000000022]" {
		t.Errorf("devices = %v", devices)
	}

	reading, err := Read(session, layout)
	if err != nil {
		t.Fatal(err)
	}
	first, second := reading.Ports[1], reading.Ports[2]
	if reading.Uptime != 3600 || !first.Up || first.Speed != 1000 || *first.Received != 5_000_000_000_001 || *first.Sent != 1 || second.Up {
		t.Errorf("reading = %+v %+v", first, second)
	}
	if first.Powered != nil || reading.PowerUsed != nil {
		t.Error("a switch without PoE values must not get any")
	}
}

func TestPower(t *testing.T) {
	agent, session := start(t)
	fill(agent)
	agent.Set(poeDetection+".1.1", gosnmp.Integer, poeDelivering)
	agent.Set(poeDetection+".1.2", gosnmp.Integer, 2)
	agent.Set(poePower+".1", gosnmp.Gauge32, uint(170))
	agent.Set(poeConsumption+".1", gosnmp.Gauge32, uint(23))
	layout, err := ReadLayout(session)
	if err != nil {
		t.Fatal(err)
	}
	reading, err := Read(session, layout)
	if err != nil {
		t.Fatal(err)
	}
	if !*reading.Ports[1].Powered || *reading.Ports[2].Powered || reading.Ports[3].Powered != nil {
		t.Errorf("ports = %+v", reading.Ports)
	}
	if *reading.PowerUsed != 23 || *reading.PowerTotal != 170 {
		t.Errorf("power = %v of %v", *reading.PowerUsed, *reading.PowerTotal)
	}
}

// Older switches have neither the bridge tables nor large counters.
func TestPlainSwitch(t *testing.T) {
	agent, session := start(t)
	for port := 1; port <= 8; port++ {
		index := fmt.Sprint(100 + port)
		agent.Set(ifType+"."+index, gosnmp.Integer, 6)
		agent.Set(ifDescr+"."+index, gosnmp.OctetString, "Port "+index)
		agent.Set(ifOperStatus+"."+index, gosnmp.Integer, 1)
		agent.Set(ifSpeed+"."+index, gosnmp.Gauge32, uint(100_000_000))
		agent.Set(ifIn+"."+index, gosnmp.Counter32, uint(7))
	}
	layout, err := ReadLayout(session)
	if err != nil {
		t.Fatal(err)
	}
	reading, err := Read(session, layout)
	if err != nil {
		t.Fatal(err)
	}
	last := reading.Ports[8]
	if len(layout.Ports) != 8 || layout.Ports[7].Fiber || last.Speed != 100 || *last.Received != 7 || last.Sent != nil {
		t.Errorf("ports = %+v, last = %+v", layout.Ports, last)
	}
}
