// Package linuxnas reads the state of a NAS with OpenMediaVault, or with plain
// Debian or Ubuntu.
//
// The API of OpenMediaVault only answers full administrators, and the others
// have none. To stay read only, the owner installs a small report script
// instead, and MagiRack starts it over SSH with a key that is not allowed to do
// anything else.
package linuxnas

import (
	"crypto/ed25519"
	"crypto/rand"
	_ "embed"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/crypto/ssh"
)

// Accounts that the setup commands create on the server. Each of them may
// start one program and nothing else.
const (
	reportUser  = "magirack"
	controlUser = "magirack-control"
)

var ErrCode = errors.New("this is not a complete connection code")

// NewKey returns a private key. It never leaves MagiRack.
func NewKey() (string, error) {
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", err
	}
	block, err := ssh.MarshalPrivateKey(private, "")
	if err != nil {
		return "", err
	}
	return string(pem.EncodeToMemory(block)), nil
}

//go:embed report.py
var reportScript string

//go:embed control.py
var controlScript string

//go:embed setup.sh
var setupScript string

const (
	// printCode ends the setup with the code that ParseCode reads. The networks
	// of Docker and of virtual machines are left out, because their addresses
	// are the same on many servers. The SSH server only tells its port when its
	// folder is there, and on Ubuntu that is not the case before the first visitor.
	printCode = `mkdir -p /run/sshd; echo
ADDRESSES=$(ip -o address show scope global | awk '$2 ~ /^(docker|br-|veth|virbr|lxcbr|lxdbr|incusbr)/ {next} {sub("/.*", "", $4); print $4}')
echo "$(echo ${ADDRESSES:-$(hostname -I)})|$(/usr/sbin/sshd -T | awk '$1 == "port" {print $2; exit}')|$(cut -d ' ' -f 1,2 /etc/ssh/ssh_host_ed25519_key.pub)" | base64 -w 0; echo; echo`
	printDone = `echo; echo "Almost done. Now press 'Check and turn on' in MagiRack."; echo`
)

// SetupCommands returns what the owner runs on the server for reading. They
// contain only the public half of the key.
func SetupCommands(key string) (string, error) {
	return commands(key, reportUser, "magirack-report", reportScript, printCode)
}

// ControlCommands returns what the owner runs to allow starting and stopping.
func ControlCommands(key string) (string, error) {
	return commands(key, controlUser, "magirack-control", controlScript, printDone)
}

func commands(key, user, program, script, last string) (string, error) {
	signer, err := ssh.ParsePrivateKey([]byte(key))
	if err != nil {
		return "", err
	}
	public := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey())))
	return strings.NewReplacer(
		"{{SCRIPT}}", strings.TrimSpace(script),
		"{{PROGRAM}}", program,
		"{{USER}}", user,
		"{{KEY}}", public,
	).Replace(strings.TrimSpace(setupScript)) + "\n" + last, nil
}

// Connection is where the server is and how to recognize it.
type Connection struct {
	// Addresses are tried at the same time, because a server can have several
	// and not all of them can be reached from outside.
	Addresses []string `json:"addresses"`
	HostKey   string   `json:"hostKey"`
}

// Shares tells whether both have an address in common.
func (c Connection) Shares(other Connection) bool {
	return slices.ContainsFunc(c.Addresses, func(address string) bool { return slices.Contains(other.Addresses, address) })
}

// ParseCode reads the code printed by the setup commands: the addresses, the
// SSH port and the host key. None of it is secret.
func ParseCode(code string) (Connection, error) {
	decoded, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(code), ""))
	if err != nil {
		return Connection{}, ErrCode
	}
	parts := strings.Split(strings.TrimSpace(string(decoded)), "|")
	if len(parts) != 3 {
		return Connection{}, ErrCode
	}
	port, err := strconv.ParseUint(parts[1], 10, 16)
	if err != nil || port == 0 {
		return Connection{}, ErrCode
	}
	key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(parts[2]))
	if err != nil || key.Type() != ssh.KeyAlgoED25519 {
		return Connection{}, ErrCode
	}
	connection := Connection{HostKey: strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key)))}
	for _, field := range strings.Fields(parts[0]) {
		address, err := netip.ParseAddr(field)
		if err == nil && !address.IsLoopback() && !address.IsLinkLocalUnicast() {
			connection.Addresses = append(connection.Addresses, net.JoinHostPort(address.String(), parts[1]))
		}
	}
	if len(connection.Addresses) == 0 {
		return Connection{}, ErrCode
	}
	return connection, nil
}
