// Package snmptest simulates an SNMP device for tests.
package snmptest

import (
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/gosnmp/gosnmp"
)

// Agent answers requests with its values.
type Agent struct {
	Community string

	mu     sync.Mutex
	values map[string]gosnmp.SnmpPDU
	wire   net.PacketConn
}

// Start listens on an address such as "127.0.0.1:0".
func Start(address, community string) (*Agent, error) {
	wire, err := net.ListenPacket("udp", address)
	if err != nil {
		return nil, err
	}
	agent := &Agent{Community: community, values: map[string]gosnmp.SnmpPDU{}, wire: wire}
	go agent.serve()
	return agent, nil
}

func (a *Agent) Port() uint16 {
	return uint16(a.wire.LocalAddr().(*net.UDPAddr).Port)
}

func (a *Agent) Close() error {
	return a.wire.Close()
}

func (a *Agent) Set(oid string, kind gosnmp.Asn1BER, value any) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.values[oid] = gosnmp.SnmpPDU{Name: "." + oid, Type: kind, Value: value}
}

func (a *Agent) serve() {
	decoder := &gosnmp.GoSNMP{Version: gosnmp.Version2c}
	buffer := make([]byte, 65535)
	for {
		count, client, err := a.wire.ReadFrom(buffer)
		if err != nil {
			return
		}
		request, err := decoder.SnmpDecodePacket(buffer[:count])
		if err != nil || request.Community != a.Community {
			continue
		}
		response := &gosnmp.SnmpPacket{
			Version: gosnmp.Version2c, Community: request.Community, PDUType: gosnmp.GetResponse,
			RequestID: request.RequestID, Variables: a.answer(request),
		}
		if encoded, err := response.MarshalMsg(); err == nil {
			a.wire.WriteTo(encoded, client)
		}
	}
}

func (a *Agent) answer(request *gosnmp.SnmpPacket) []gosnmp.SnmpPDU {
	a.mu.Lock()
	defer a.mu.Unlock()
	var answers []gosnmp.SnmpPDU
	if request.PDUType == gosnmp.GetRequest {
		for _, wanted := range request.Variables {
			value, ok := a.values[strings.TrimPrefix(wanted.Name, ".")]
			if !ok {
				value = gosnmp.SnmpPDU{Name: wanted.Name, Type: gosnmp.NoSuchInstance}
			}
			answers = append(answers, value)
		}
		return answers
	}
	oids := make([]string, 0, len(a.values))
	for oid := range a.values {
		oids = append(oids, oid)
	}
	slices.SortFunc(oids, compare)
	start := strings.TrimPrefix(request.Variables[0].Name, ".")
	for _, oid := range oids {
		if compare(oid, start) > 0 && len(answers) < max(1, int(request.MaxRepetitions)) {
			answers = append(answers, a.values[oid])
		}
	}
	if len(answers) == 0 {
		answers = append(answers, gosnmp.SnmpPDU{Name: request.Variables[0].Name, Type: gosnmp.EndOfMibView})
	}
	return answers
}

// compare orders OIDs by their numbers.
func compare(a, b string) int {
	numbers := func(oid string) []int {
		var list []int
		for part := range strings.SplitSeq(oid, ".") {
			number, _ := strconv.Atoi(part)
			list = append(list, number)
		}
		return list
	}
	return slices.Compare(numbers(a), numbers(b))
}
