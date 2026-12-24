package pfsense

import (
	"strconv"
	"strings"
)

// FilterProgram writes the log lines about blocked and allowed packets.
const FilterProgram = "filterlog"

// Packet is a line of the firewall log.
type Packet struct {
	Blocked bool
	// Incoming is true for packets that came into the interface.
	Incoming bool
	Device   string
	// Rule is the number of the rule that decided.
	Rule     string
	Protocol string
	Source   string
	Target   string
	// The ports are zero for protocols without ports.
	SourcePort, TargetPort int
}

// ParsePacket reads the comma-separated text of a line. It returns false for
// lines that are not about a blocked or allowed packet.
func ParsePacket(text string) (Packet, bool) {
	fields := strings.Split(text, ",")
	if strings.HasPrefix(fields[0], "error=") {
		fields = fields[1:]
	}
	// Rule, part, anchor, number, interface, reason, action, direction and IP version.
	if len(fields) < 9 {
		return Packet{}, false
	}
	packet := Packet{Rule: fields[3], Device: fields[4], Blocked: fields[6] == "block", Incoming: fields[7] == "in"}
	if !packet.Blocked && fields[6] != "pass" {
		return Packet{}, false
	}
	version, rest := fields[8], fields[9:]
	switch {
	case version == "4" && len(rest) >= 11:
		// Type of service, congestion, hops, ID, offset, flags, protocol number.
		packet.Protocol, rest = rest[7], rest[8:]
	case version == "6" && len(rest) >= 8:
		// Class, flow and hops. The number of the protocol follows its name.
		packet.Protocol, rest = rest[3], rest[5:]
	default:
		return Packet{}, false
	}
	packet.Protocol = strings.ToLower(packet.Protocol)
	packet.Source, packet.Target = rest[1], rest[2]
	if len(rest) >= 5 && (packet.Protocol == "tcp" || packet.Protocol == "udp" || packet.Protocol == "sctp") {
		packet.SourcePort, _ = strconv.Atoi(rest[3])
		packet.TargetPort, _ = strconv.Atoi(rest[4])
	}
	return packet, true
}
