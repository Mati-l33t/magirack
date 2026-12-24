package server

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"net/http"
	"net/netip"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/Mati-l33t/magirack/internal/monitor"
	"github.com/Mati-l33t/magirack/internal/netswitch"
	"github.com/Mati-l33t/magirack/internal/pfsense"
	"github.com/Mati-l33t/magirack/internal/snmp"
)

const (
	// FirewallSetting and SwitchSetting are where the connections are saved.
	FirewallSetting = "pfsense"
	SwitchSetting   = "switch"

	snmpTestTimeout = 20 * time.Second
	routesFile      = "/proc/net/route"
)

// snmpDevice is a network device that is read over SNMP.
type snmpDevice struct {
	name string
	// setting is where the connection is saved, and communitySetting holds the
	// community string that the owner is asked to enter in the device.
	setting, communitySetting string
	// communityLength is as long as the device allows.
	communityLength int
	// community matches what the device accepts from the owner.
	community     *regexp.Regexp
	communityHelp string
	// guess suggests an address before the first connection.
	guess   func() string
	test    func(context.Context, snmp.Connection) error
	explain func(error) string
	connect func(*snmp.Connection)
	// forget deletes what else was kept about the device. It can be nil.
	forget func() error
	// status returns what is known about the connected device.
	status func() (name, version string, problem *monitor.Problem)
}

func (s *Server) firewallDevice() snmpDevice {
	return snmpDevice{
		name: "pfSense", setting: FirewallSetting, communitySetting: "pfsense-community", communityLength: 26,
		// pfSense accepts more characters, but some of them break its configuration.
		community:     regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`),
		communityHelp: "The community string may only have letters, digits, dots, dashes and underscores.",
		guess: func() string {
			if s.Isolated {
				return ""
			}
			routes, _ := os.ReadFile(routesFile)
			return gateway(string(routes))
		},
		test: pfsense.Test, explain: explainFirewall, connect: s.Monitor.ConnectFirewall, forget: s.forgetFirewall,
		status: func() (string, string, *monitor.Problem) {
			if current := s.Monitor.Firewall(); current != nil {
				return current.Name, current.Version, current.Problem
			}
			return "", "", nil
		},
	}
}

func (s *Server) switchDevice() snmpDevice {
	return snmpDevice{
		// Zyxel switches allow no more than 20 characters.
		name: "the switch", setting: SwitchSetting, communitySetting: "switch-community", communityLength: 20,
		community:     regexp.MustCompile(`^[!-~]{1,64}$`),
		communityHelp: "The community string may only have letters, digits and signs, without spaces.",
		guess:         func() string { return "" },
		test:          netswitch.Test, explain: explainSwitch, connect: s.Monitor.ConnectSwitch,
		status: func() (string, string, *monitor.Problem) {
			if current := s.Monitor.Switch(); current != nil {
				return current.Name, current.Model, current.Problem
			}
			return "", "", nil
		},
	}
}

type snmpInfo struct {
	Connected bool `json:"connected"`
	// Address is the saved one, or a guess before the first connection.
	Address string `json:"address"`
	// Community is empty while the connection works, because nobody needs it then.
	Community string `json:"community"`
	Name      string `json:"name"`
	// Version is the version of pfSense or the model of the switch.
	Version string           `json:"version"`
	Problem *monitor.Problem `json:"problem"`
}

func (s *Server) snmpInfo(device snmpDevice) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		var info snmpInfo
		var saved snmp.Connection
		var err error
		if info.Connected, err = s.Store.Setting(device.setting, &saved); err != nil {
			s.internalError(w, err)
			return
		}
		info.Name, info.Version, info.Problem = device.status()
		switch {
		case !info.Connected:
			info.Address = device.guess()
			if info.Community, err = s.community(device); err != nil {
				s.internalError(w, err)
				return
			}
		case info.Problem != nil:
			info.Address, info.Community = saved.Host, saved.Community
		default:
			info.Address = saved.Host
		}
		s.reply(w, http.StatusOK, info)
	}
}

// community creates the community string when it is needed for the first time.
func (s *Server) community(device snmpDevice) (string, error) {
	s.keyMu.Lock()
	defer s.keyMu.Unlock()
	var community string
	if found, err := s.Store.Setting(device.communitySetting, &community); found || err != nil {
		return community, err
	}
	community = rand.Text()[:device.communityLength]
	return community, s.Store.SaveSetting(device.communitySetting, community)
}

// gateway finds the router of this computer, which is often the firewall. It
// reads the format of /proc/net/route and returns nothing when there is none.
func gateway(routes string) string {
	for line := range strings.Lines(routes) {
		fields := strings.Fields(line)
		if len(fields) < 3 || fields[1] != "00000000" {
			continue
		}
		raw, err := hex.DecodeString(fields[2])
		if err != nil || len(raw) != 4 {
			continue
		}
		var address [4]byte
		binary.NativeEndian.PutUint32(address[:], binary.BigEndian.Uint32(raw))
		return netip.AddrFrom4(address).String()
	}
	return ""
}

// connectSNMP reads the device once before saving the connection.
func (s *Server) connectSNMP(device snmpDevice) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var form struct{ Address, Community string }
		if !s.readForm(w, r, &form) {
			return
		}
		host, port, err := snmp.ParseAddress(form.Address)
		if err != nil {
			s.reply(w, http.StatusBadRequest, failure{"Enter the address of " + device.name + ", for example 192.168.1.1."})
			return
		}
		community := strings.TrimSpace(form.Community)
		if community != "" && !device.community.MatchString(community) {
			s.reply(w, http.StatusBadRequest, failure{device.communityHelp})
			return
		}
		if community == "" {
			var saved snmp.Connection
			connected, err := s.Store.Setting(device.setting, &saved)
			if err != nil {
				s.internalError(w, err)
				return
			}
			if connected && (saved.Host != host || saved.Port != port) {
				// Another device must not get to know it by accident.
				s.reply(w, http.StatusBadRequest, failure{"Enter the community string too, because this is another address."})
				return
			}
			if community, err = s.community(device); err != nil {
				s.internalError(w, err)
				return
			}
		}
		connection := snmp.Connection{Host: host, Port: port, Community: community}
		ctx, cancel := context.WithTimeout(r.Context(), snmpTestTimeout)
		defer cancel()
		if err := device.test(ctx, connection); err != nil {
			s.Log.Warn("connecting to "+device.name+" failed", "error", err)
			s.reply(w, http.StatusBadGateway, failure{device.explain(err)})
			return
		}
		if err := s.Store.SaveSetting(device.setting, connection); err != nil {
			s.internalError(w, err)
			return
		}
		device.connect(&connection)
		w.WriteHeader(http.StatusNoContent)
	}
}

func explainFirewall(err error) string {
	if errors.Is(err, pfsense.ErrModules) {
		return "This device answers, but does not share all values. Check the address, and that MibII, PF and Host Resources are ticked in pfSense."
	}
	return "pfSense does not answer. Check the address, that SNMP is enabled and saved, and that the community string is the same. " +
		"If MagiRack is in another network than pfSense's LAN, allow UDP port 161 from MagiRack in the firewall rules."
}

func explainSwitch(err error) string {
	if errors.Is(err, netswitch.ErrPorts) {
		return "This device answers, but it lists no network ports. Check that the address is the one of the switch."
	}
	return "The switch does not answer. Check the address, that SNMP is enabled and applied, and that the community string is the same."
}

func (s *Server) disconnectSNMP(device snmpDevice) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		// The next connection gets a new community string.
		if err := errors.Join(s.Store.DeleteSetting(device.setting), s.Store.DeleteSetting(device.communitySetting)); err != nil {
			s.internalError(w, err)
			return
		}
		device.connect(nil)
		if device.forget != nil {
			if err := device.forget(); err != nil {
				s.internalError(w, err)
				return
			}
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
