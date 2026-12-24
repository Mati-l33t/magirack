// Package nut reads battery backups from Network UPS Tools (NUT).
package nut

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	usualPort = 3493
	patience  = 10 * time.Second
	// mostLines limits the length of an answer.
	mostLines = 2000
)

var (
	// ErrDriver is returned while the server has no contact with its UPS.
	ErrDriver = errors.New("NUT has no contact with the UPS")
	// ErrNone is returned when the server does not know the UPS, or any at all.
	ErrNone = errors.New("NUT does not know this UPS")
	// ErrAddress is returned for an address that cannot be used.
	ErrAddress = errors.New("this is not an address")

	hostName = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?$`)
	upsName  = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
)

// UPS is what NUT tells about one battery backup.
type UPS struct {
	Name string `json:"name"`
	// Values have the names that NUT gives them, as in "battery.charge".
	Values map[string]string `json:"values"`
}

// Connection leads to one UPS of a server.
type Connection struct {
	Host string `json:"host"`
	Port int    `json:"port"`
	Name string `json:"name"`
}

// Address leaves out the usual port.
func (c Connection) Address() string {
	if c.Port == usualPort {
		return c.Host
	}
	return net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

// Parse reads what the owner typed. Without a port it uses the one of NUT.
func Parse(address, name string) (Connection, error) {
	connection := Connection{Host: strings.TrimSpace(address), Port: usualPort, Name: strings.TrimSpace(name)}
	if host, port, err := net.SplitHostPort(connection.Host); err == nil {
		number, err := strconv.ParseUint(port, 10, 16)
		if err != nil || number == 0 {
			return connection, ErrAddress
		}
		connection.Host, connection.Port = host, int(number)
	}
	if _, err := netip.ParseAddr(connection.Host); err != nil && !hostName.MatchString(connection.Host) {
		return connection, ErrAddress
	}
	if connection.Name != "" && !upsName.MatchString(connection.Name) {
		return connection, ErrNone
	}
	return connection, nil
}

// Session is an open connection to a server.
type Session struct {
	conn   net.Conn
	reader *bufio.Scanner
	// forget ends the watch on the context.
	forget func() bool
}

// Open connects to the server. The session closes when the context ends.
func Open(ctx context.Context, connection Connection) (*Session, error) {
	dialer := net.Dialer{Timeout: patience}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(connection.Host, strconv.Itoa(connection.Port)))
	if err != nil {
		return nil, err
	}
	forget := context.AfterFunc(ctx, func() { conn.Close() })
	return &Session{conn: conn, reader: bufio.NewScanner(conn), forget: forget}, nil
}

func (s *Session) Close() error {
	s.forget()
	return s.conn.Close()
}

// Names lists the UPS devices of the server.
func (s *Session) Names() ([]string, error) {
	rows, err := s.list("UPS")
	var names []string
	for _, row := range rows {
		if len(row) > 0 {
			names = append(names, row[0])
		}
	}
	return names, err
}

// Read returns the current values of a UPS.
func (s *Session) Read(name string) (UPS, error) {
	ups := UPS{Name: name, Values: map[string]string{}}
	rows, err := s.list("VAR", name)
	for _, row := range rows {
		if len(row) == 3 {
			ups.Values[row[1]] = row[2]
		}
	}
	return ups, err
}

// list asks for a list and returns the words of its lines, without the first one.
func (s *Session) list(what ...string) ([][]string, error) {
	if err := s.conn.SetDeadline(time.Now().Add(patience)); err != nil {
		return nil, err
	}
	title := "LIST " + strings.Join(what, " ")
	if _, err := fmt.Fprintf(s.conn, "%s\n", title); err != nil {
		return nil, err
	}
	var rows [][]string
	for begun := false; len(rows) < mostLines; {
		if !s.reader.Scan() {
			return nil, errors.Join(errors.New("NUT ended the connection"), s.reader.Err())
		}
		line := strings.TrimSpace(s.reader.Text())
		switch {
		case strings.HasPrefix(line, "ERR "):
			return nil, explain(strings.TrimPrefix(line, "ERR "))
		case line == "BEGIN "+title:
			begun = true
		case line == "END "+title:
			return rows, nil
		case begun:
			rows = append(rows, split(line)[1:])
		default:
			return nil, fmt.Errorf("this is not NUT: %.40q", line)
		}
	}
	return nil, errors.New("the answer is too long")
}

func explain(code string) error {
	switch word, _, _ := strings.Cut(code, " "); word {
	case "DRIVER-NOT-CONNECTED", "DATA-STALE":
		return ErrDriver
	case "UNKNOWN-UPS":
		return ErrNone
	default:
		return fmt.Errorf("NUT refused: %s", code)
	}
}

// split separates the words of a line. Those in quotes can have spaces, and a
// backslash stands before quotes and backslashes in them. There is always one.
func split(line string) []string {
	var words []string
	var word strings.Builder
	quoted, escaped, started := false, false, false
	for _, letter := range line {
		switch {
		case escaped:
			word.WriteRune(letter)
			escaped = false
		case letter == '\\':
			escaped = true
		case letter == '"':
			quoted, started = !quoted, true
		case letter == ' ' && !quoted:
			if started {
				words = append(words, word.String())
			}
			word.Reset()
			started = false
		default:
			word.WriteRune(letter)
			started = true
		}
	}
	if started || len(words) == 0 {
		words = append(words, word.String())
	}
	return words
}

// SeveralError is returned when the owner has to choose a UPS.
type SeveralError struct {
	Names []string
}

func (e *SeveralError) Error() string {
	return "NUT knows several UPS devices: " + strings.Join(e.Names, ", ")
}

// Test reads the UPS once. Without a name it finds the only one of the server.
func Test(ctx context.Context, connection Connection) (Connection, error) {
	session, err := Open(ctx, connection)
	if err != nil {
		return connection, err
	}
	defer session.Close()
	if connection.Name == "" {
		names, err := session.Names()
		switch {
		case err != nil:
			return connection, err
		case len(names) == 0:
			return connection, ErrNone
		case len(names) > 1:
			return connection, &SeveralError{names}
		}
		connection.Name = names[0]
	}
	_, err = session.Read(connection.Name)
	return connection, err
}
