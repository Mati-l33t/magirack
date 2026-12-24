package server

import (
	"errors"
	"io"
	"math"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Mati-l33t/magirack/internal/pfsense"
	"github.com/Mati-l33t/magirack/internal/snmp"
	"github.com/Mati-l33t/magirack/internal/store"
)

const (
	// ReportsSetting remembers the program on the firewall after its first report.
	ReportsSetting = "pfsense-reports"
	// reportKeySetting holds the key that encrypts the reports.
	reportKeySetting = "pfsense-report-key"

	// reportGap is after how long a report may be older than the one before,
	// because the clock of the firewall was wrong.
	reportGap = 2 * time.Minute

	reportTimeout  = 30 * time.Second
	packetPeriod   = 24 * time.Hour
	packetLines    = 200
	mostNamesFound = 50

	// reportsAtOnce limits the memory that strangers can fill.
	reportsAtOnce = 8
)

// Reports is what is known about the program on the firewall.
type Reports struct {
	Version int `json:"version"`
}

// reportOrder refuses reports that somebody has recorded and sends again.
type reportOrder struct {
	reading reportsBeingRead
	mu      sync.Mutex
	sent    int64
	arrived time.Time
	version int
	// problems were in the last state.
	problems []string
}

// reportsBeingRead are the addresses that are sending a report now. One of them
// alone cannot keep the firewall out.
type reportsBeingRead struct {
	mu   sync.Mutex
	from map[string]bool
}

func (r *reportsBeingRead) begin(address string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.from[address] || len(r.from) >= reportsAtOnce {
		return false
	}
	if r.from == nil {
		r.from = map[string]bool{}
	}
	r.from[address] = true
	return true
}

func (r *reportsBeingRead) end(address string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.from, address)
}

func (o *reportOrder) accept(report pfsense.Report) bool {
	if report.Sent <= o.sent && time.Since(o.arrived) < reportGap {
		return false
	}
	o.sent, o.arrived = report.Sent, time.Now()
	return true
}

// firewallReport takes what the program on the firewall sends. The key for the
// encryption shows that it is allowed to.
func (s *Server) firewallReport(w http.ResponseWriter, r *http.Request) {
	var key string
	found, err := s.Store.Setting(reportKeySetting, &key)
	if err != nil {
		s.internalError(w, err)
		return
	}
	refuse := func() { s.reply(w, http.StatusForbidden, failure{pfsense.ErrReport.Error()}) }
	if !found || s.Monitor.Firewall() == nil {
		refuse()
		return
	}
	address := s.clientAddress(r)
	if !s.reportOrder.reading.begin(address) {
		s.reply(w, http.StatusServiceUnavailable, failure{"too many reports at once"})
		return
	}
	defer s.reportOrder.reading.end(address)
	http.NewResponseController(w).SetReadDeadline(time.Now().Add(reportTimeout))
	sealed, err := io.ReadAll(http.MaxBytesReader(w, r.Body, pfsense.MostPacked))
	if err != nil {
		s.reply(w, http.StatusBadRequest, failure{"the report is incomplete or too long"})
		return
	}
	report, err := pfsense.OpenReport(key, sealed)
	if err != nil {
		if !errors.Is(err, pfsense.ErrReport) {
			s.Log.Warn("reading a report of pfSense", "error", err)
		}
		refuse()
		return
	}
	order := &s.reportOrder
	order.mu.Lock()
	defer order.mu.Unlock()
	if !order.accept(report) {
		refuse()
		return
	}
	if report.Version != order.version {
		if err := s.Store.SaveSetting(ReportsSetting, Reports{report.Version}); err != nil {
			s.internalError(w, err)
			return
		}
		s.Log.Info("pfSense sends reports", "version", report.Version)
		order.version = report.Version
	}
	if report.State != nil && !slices.Equal(report.State.Problems, order.problems) {
		order.problems = report.State.Problems
		if len(order.problems) > 0 {
			s.Log.Warn("pfSense could not read everything", "problems", strings.Join(order.problems, "; "))
		}
	}
	known, err := s.FirewallLog.Receive(report)
	if err != nil {
		s.internalError(w, err)
		return
	}
	s.reply(w, http.StatusOK, reportAnswer{Known: known, Stateless: !s.Monitor.ReceiveReport(report.State)})
}

type reportAnswer struct {
	// Known is the time of the newest line, in microseconds.
	Known int64 `json:"known"`
	// Stateless asks the program to send the state now.
	Stateless bool `json:"stateless"`
}

type reportInfo struct {
	// Address is where the firewall reaches MagiRack.
	Address string `json:"address"`
	// Commands install the program and contain its key. Remove takes it off again.
	Commands string `json:"commands"`
	Remove   string `json:"remove"`
	// Installed is true once a report has arrived.
	Installed bool `json:"installed"`
	// Outdated is true when MagiRack has a newer program for the firewall.
	Outdated bool `json:"outdated"`
}

// firewallReports tells how to install the program. The owner can choose another address.
func (s *Server) firewallReports(w http.ResponseWriter, r *http.Request) {
	info := reportInfo{Address: r.URL.Query().Get("address"), Remove: pfsense.RemoveCommands}
	var connection snmp.Connection
	connected, err := s.Store.Setting(FirewallSetting, &connection)
	if err != nil {
		s.internalError(w, err)
		return
	}
	if !connected {
		s.reply(w, http.StatusConflict, failure{"Connect pfSense first."})
		return
	}
	if info.Address == "" {
		info.Address = s.ownAddress(r, connection.Host)
	}
	key, err := s.reportKey()
	if err != nil {
		s.internalError(w, err)
		return
	}
	if info.Commands, err = pfsense.SetupCommands(info.Address, key); err != nil {
		s.reply(w, http.StatusBadRequest, failure{"Enter an address like http://192.168.1.10:8420."})
		return
	}
	var program Reports
	if info.Installed, err = s.Store.Setting(ReportsSetting, &program); err != nil {
		s.internalError(w, err)
		return
	}
	info.Outdated = info.Installed && program.Version < pfsense.ReportVersion
	s.reply(w, http.StatusOK, info)
}

// reportKey creates the key when it is needed for the first time.
func (s *Server) reportKey() (string, error) {
	s.keyMu.Lock()
	defer s.keyMu.Unlock()
	var key string
	if found, err := s.Store.Setting(reportKeySetting, &key); found || err != nil {
		return key, err
	}
	key = pfsense.NewReportKey()
	return key, s.Store.SaveSetting(reportKeySetting, key)
}

// ownAddress guesses where a device in the network reaches this app: at the
// local address that leads to the device, and the port of this request. In a
// Docker container it is the address that the browser uses.
func (s *Server) ownAddress(r *http.Request, device string) string {
	if s.Isolated {
		if s.encrypted(r) {
			return "https://" + r.Host
		}
		return "http://" + r.Host
	}
	local, _ := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
	if local == nil {
		return ""
	}
	_, port, err := net.SplitHostPort(local.String())
	if err != nil {
		return ""
	}
	// This sends nothing. It only asks the system for the way.
	route, err := net.Dial("udp", net.JoinHostPort(device, "9"))
	if err != nil {
		return ""
	}
	defer route.Close()
	host, _, err := net.SplitHostPort(route.LocalAddr().String())
	if err != nil {
		return ""
	}
	return "http://" + net.JoinHostPort(host, port)
}

// forgetFirewall deletes what the reports brought, before another firewall is connected.
func (s *Server) forgetFirewall() error {
	s.reportOrder.mu.Lock()
	defer s.reportOrder.mu.Unlock()
	s.reportOrder.sent, s.reportOrder.version, s.reportOrder.problems = 0, 0, nil
	return errors.Join(s.Store.DeleteSetting(reportKeySetting), s.Store.DeleteSetting(ReportsSetting), s.FirewallLog.Forget())
}

// packetLine adds the names to an entry of the firewall log.
type packetLine struct {
	store.Packets
	Network    string `json:"network"`
	SourceName string `json:"sourceName"`
	TargetName string `json:"targetName"`
	RuleName   string `json:"ruleName"`
}

// packets returns the newest entries of the firewall log, or those before a time.
func (s *Server) packets(w http.ResponseWriter, r *http.Request) {
	names := s.Monitor.FirewallNames()
	query := store.PacketQuery{
		Before: number(r, "before", math.MaxInt64), Limit: int(min(max(number(r, "limit", packetLines), 1), mostLogLines)),
		Search: strings.TrimSpace(r.URL.Query().Get("search")),
	}
	switch r.URL.Query().Get("action") {
	case "blocked":
		query.Blocked = new(true)
	case "allowed":
		query.Blocked = new(false)
	}
	if query.Search != "" {
		query.Addresses, query.Rules, query.Devices = named(names.Devices, query.Search), named(names.Rules, query.Search), named(names.Networks, query.Search)
	}
	list, err := s.FirewallLog.Packets(query)
	lines := make([]packetLine, len(list))
	for index, entry := range list {
		lines[index] = packetLine{
			Packets: entry, Network: names.Networks[entry.Device], SourceName: names.Devices[entry.Source],
			TargetName: names.Devices[entry.Target], RuleName: names.Rules[entry.Rule],
		}
	}
	s.recorded(w, lines, err)
}

// named finds what has a text in its name.
func named(names map[string]string, search string) []string {
	var found []string
	for id, name := range names {
		if strings.Contains(strings.ToLower(name), strings.ToLower(search)) && len(found) < mostNamesFound {
			found = append(found, id)
		}
	}
	return found
}

type packetSource struct {
	store.PacketCount
	Name string `json:"name"`
}

// packetTotals sums up the firewall log of the last day.
func (s *Server) packetTotals(w http.ResponseWriter, _ *http.Request) {
	totals, err := s.FirewallLog.Totals(packetPeriod)
	names := s.Monitor.FirewallNames()
	sources := make([]packetSource, len(totals.Sources))
	for index, source := range totals.Sources {
		sources[index] = packetSource{source, names.Devices[source.Address]}
	}
	s.recorded(w, struct {
		store.PacketTotals
		Sources []packetSource `json:"sources"`
	}{totals, sources}, err)
}

// firewallLines returns the newest lines of the other logs, or those before a time.
func (s *Server) firewallLines(w http.ResponseWriter, r *http.Request) {
	lines, err := s.FirewallLog.Lines(logQuery(r), r.URL.Query().Get("topic"))
	s.recorded(w, lines, err)
}

// ReportsExpected tells the monitor at the start whether to wait for reports.
func ReportsExpected(database *store.Store) (bool, error) {
	var program Reports
	return database.Setting(ReportsSetting, &program)
}
