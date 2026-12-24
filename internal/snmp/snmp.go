// Package snmp reads values from network devices over SNMP version 2c.
package snmp

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gosnmp/gosnmp"
)

const (
	defaultPort = 161
	timeout     = 3 * time.Second
	retries     = 1
	repetitions = 20
)

var (
	ErrAddress    = errors.New("the address has to look like 192.0.2.1")
	ErrNoResponse = errors.New("the device does not answer over SNMP")
)

// Connection is what is needed to read a device.
type Connection struct {
	Host string `json:"host"`
	Port uint16 `json:"port"`
	// Community works like a password for reading.
	Community string `json:"community"`
}

var hostName = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)

// ParseAddress reads a host with an optional port.
func ParseAddress(text string) (host string, port uint16, err error) {
	text = strings.TrimSpace(text)
	if address, err := netip.ParseAddr(text); err == nil {
		return address.String(), defaultPort, nil
	}
	port = defaultPort
	if name, number, err := net.SplitHostPort(text); err == nil {
		parsed, err := strconv.ParseUint(number, 10, 16)
		if err != nil || parsed == 0 {
			return "", 0, ErrAddress
		}
		text, port = name, uint16(parsed)
	}
	if _, err := netip.ParseAddr(text); err != nil && !hostName.MatchString(text) {
		return "", 0, ErrAddress
	}
	return text, port, nil
}

// Values are the answers by OID, without a dot in front.
type Values map[string]gosnmp.SnmpPDU

// Number returns nil when the device does not have the value.
func (v Values) Number(oid string) *float64 {
	entry, ok := v[oid]
	if !ok {
		return nil
	}
	switch entry.Value.(type) {
	case int, int32, int64, uint, uint32, uint64:
		number, _ := gosnmp.ToBigInt(entry.Value).Float64()
		return &number
	default:
		return nil
	}
}

func (v Values) Text(oid string) string {
	switch value := v[oid].Value.(type) {
	case []byte:
		return strings.TrimRight(string(value), "\x00")
	case string:
		return value
	default:
		return ""
	}
}

// Bytes returns a value that is no text, such as a hardware address.
func (v Values) Bytes(oid string) []byte {
	value, _ := v[oid].Value.([]byte)
	return value
}

// Session belongs to one goroutine at a time.
type Session struct {
	client *gosnmp.GoSNMP
}

func Open(ctx context.Context, connection Connection) (*Session, error) {
	client := &gosnmp.GoSNMP{
		Context: ctx, Target: connection.Host, Port: connection.Port, Community: connection.Community,
		Version: gosnmp.Version2c, Timeout: timeout, Retries: retries, MaxOids: gosnmp.MaxOids, MaxRepetitions: repetitions,
	}
	if err := client.Connect(); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNoResponse, err)
	}
	return &Session{client}, nil
}

func (s *Session) Close() {
	s.client.Conn.Close()
}

// Get reads single values. Unknown ones are left out.
func (s *Session) Get(oids ...string) (Values, error) {
	values := Values{}
	for len(oids) > 0 {
		count := min(len(oids), repetitions)
		packet, err := s.client.Get(oids[:count])
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrNoResponse, err)
		}
		values.add(packet.Variables)
		oids = oids[count:]
	}
	return values, nil
}

// Walk reads everything below the given OIDs.
func (s *Session) Walk(roots ...string) (Values, error) {
	values := Values{}
	for _, root := range roots {
		found, err := s.client.BulkWalkAll(root)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrNoResponse, err)
		}
		values.add(found)
	}
	return values, nil
}

func (v Values) add(variables []gosnmp.SnmpPDU) {
	for _, variable := range variables {
		switch variable.Type {
		case gosnmp.NoSuchObject, gosnmp.NoSuchInstance, gosnmp.EndOfMibView, gosnmp.Null:
		default:
			v[strings.TrimPrefix(variable.Name, ".")] = variable
		}
	}
}

// Below returns the values of one table column by their index.
func (v Values) Below(column string) map[string]gosnmp.SnmpPDU {
	found := map[string]gosnmp.SnmpPDU{}
	for oid, value := range v {
		if index, ok := strings.CutPrefix(oid, column+"."); ok {
			found[index] = value
		}
	}
	return found
}
