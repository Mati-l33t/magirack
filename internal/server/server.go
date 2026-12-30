// Package server is the HTTP interface of the app.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Mati-l33t/magirack/internal/alerts"
	"github.com/Mati-l33t/magirack/internal/auth"
	"github.com/Mati-l33t/magirack/internal/control"
	"github.com/Mati-l33t/magirack/internal/history"
	"github.com/Mati-l33t/magirack/internal/icons"
	"github.com/Mati-l33t/magirack/internal/images"
	"github.com/Mati-l33t/magirack/internal/logbook"
	"github.com/Mati-l33t/magirack/internal/monitor"
	"github.com/Mati-l33t/magirack/internal/proxmox"
	"github.com/Mati-l33t/magirack/internal/store"
	"github.com/Mati-l33t/magirack/internal/update"
)

const (
	// maxBodySize is enough for the links of a guest with all its apps.
	maxBodySize = 64 << 10
	// readTimeout is longer than any answer takes, because it ends the work on a request too.
	readTimeout = 2 * time.Minute
)

var taskID = regexp.MustCompile(`^UPID:[A-Za-z0-9:@!._\\-]{1,250}$`)

// Server needs all of its public fields.
type Server struct {
	Auth    *auth.Auth
	Monitor *monitor.Service
	Store   *store.Store
	Icons   *icons.Library
	Control *control.Control
	Updates *update.Checker
	Images  *images.Checker
	Alerts  *alerts.Watch
	Sender  *alerts.Sender
	History *history.Recorder
	Logbook *logbook.Book
	// FirewallLog keeps what the program on the firewall sends.
	FirewallLog *logbook.Firewall
	// Power keeps the power cuts.
	Power *logbook.Power
	// Files is the built browser app.
	Files fs.FS
	// Proxies are trusted to tell the real address of a client. They come from the configuration file.
	Proxies []netip.Addr
	// Isolated is true in a Docker container, whose own addresses mean nothing in the network.
	Isolated bool
	Log      *slog.Logger

	// connecting lets changes of the Proxmox connections take turns.
	connecting sync.Mutex
	// websiteMu lets changes of the websites take turns.
	websiteMu sync.Mutex
	// keyMu keeps two requests from creating a key at the same time.
	keyMu sync.Mutex
	// reportOrder looks after the reports of the firewall.
	reportOrder reportOrder
	// proxies are trusted as well.
	proxies savedProxies
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/session", s.session)
	mux.HandleFunc("POST /api/setup", s.setup)
	mux.HandleFunc("POST /api/login", s.login)
	mux.HandleFunc("POST /api/logout", s.logout)
	mux.HandleFunc("POST /api/firewall/report", s.firewallReport)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		s.reply(w, http.StatusNotFound, failure{"not found"})
	})

	own, visible := s.routes()
	for pattern, handler := range own {
		mux.Handle(pattern, s.allow(auth.FullAccess, handler))
	}
	for pattern, handler := range visible {
		mux.Handle(pattern, s.allow(auth.ViewAccess, handler))
	}
	mux.HandleFunc("GET /api/icons/{id}", s.forPictures(s.icon))
	mux.Handle("/", staticFiles(s.Files))

	return headers(http.NewCrossOriginProtection().Handler(mux))
}

// routes returns what only the owner may use, and what the view-only login can
// see as well. The second list has no logs, because apps write private things there.
func (s *Server) routes() (own, visible map[string]http.HandlerFunc) {
	power, consoles, backups := control.GuestPower, control.GuestConsoles, control.GuestBackups
	own = map[string]http.HandlerFunc{
		"POST /api/password":         s.changePassword,
		"GET /api/two-factor":        s.twoFactor,
		"POST /api/two-factor/setup": s.prepareTwoFactor,
		"PUT /api/two-factor":        s.enableTwoFactor,
		"DELETE /api/two-factor":     s.disableTwoFactor,
		"GET /api/view-login":        s.viewLogin,
		"PUT /api/view-login":        s.saveViewLogin,
		"DELETE /api/view-login":     s.removeViewLogin,

		"GET /api/proxies":              s.proxyInfo,
		"POST /api/proxies":             s.trustProxy,
		"DELETE /api/proxies/{address}": s.forgetProxy,

		"GET /api/proxmox":                      s.connections,
		"POST /api/proxmox":                     s.add,
		"PUT /api/proxmox/{server}":             s.withServer(s.connect),
		"DELETE /api/proxmox/{server}":          s.withServer(s.disconnect),
		"GET /api/proxmox/{server}/control":     s.guestControl(power),
		"PUT /api/proxmox/{server}/control":     s.enableGuestControl(power),
		"DELETE /api/proxmox/{server}/control":  s.disableGuestControl(power),
		"GET /api/proxmox/{server}/consoles":    s.guestControl(consoles),
		"PUT /api/proxmox/{server}/consoles":    s.enableGuestControl(consoles),
		"DELETE /api/proxmox/{server}/consoles": s.disableGuestControl(consoles),
		"GET /api/proxmox/{server}/backups":     s.guestControl(backups),
		"PUT /api/proxmox/{server}/backups":     s.enableGuestControl(backups),
		"DELETE /api/proxmox/{server}/backups":  s.disableGuestControl(backups),
		"GET /api/nas":                          s.nasServers,
		"POST /api/nas":                         s.connectNAS,
		"POST /api/nas/truenas":                 s.connectTrueNAS,
		"POST /api/nas/pbs":                     s.connectBackupServer,
		"DELETE /api/nas/{server}":              s.withNAS(s.disconnectNAS),
		"GET /api/nas/{server}/log":             s.withNAS(s.nasLog),
		"GET /api/nas/{server}/stops":           s.withNAS(s.nasStops),
		"GET /api/nas/{server}/apps/{app}/log":  s.withNAS(s.nasAppLog),
		"GET /api/nas/{server}/control":         s.withNAS(s.nasControl),
		"PUT /api/nas/{server}/control":         s.withNAS(s.enableNASControl),
		"DELETE /api/nas/{server}/control":      s.withNAS(s.disableNASControl),
		"POST /api/nas/{server}/power":          s.withNAS(s.powerNAS),
		"GET /api/firewall":                     s.snmpInfo(s.firewallDevice()),
		"PUT /api/firewall":                     s.connectSNMP(s.firewallDevice()),
		"DELETE /api/firewall":                  s.disconnectSNMP(s.firewallDevice()),
		"GET /api/switch":                       s.snmpInfo(s.switchDevice()),
		"PUT /api/switch":                       s.connectSNMP(s.switchDevice()),
		"DELETE /api/switch":                    s.disconnectSNMP(s.switchDevice()),
		"PUT /api/signs":                        s.saveSigns,
		"PUT /api/brand":                        s.saveBrand,

		"GET /api/hosts/{host}/tasks/{task}/log": s.taskLog,
		"GET /api/hosts/{host}/journal":          s.journal,
		"GET /api/guests/{guest}/tasks":          s.guestTasks,
		"PUT /api/guests/{guest}/profile":        s.saveProfile,
		"POST /api/guests/{guest}/power":         s.powerGuest,
		"POST /api/guests/{guest}/backup":        s.backupGuest,
		"GET /api/guests/{guest}/console":        s.console,
		"PUT /api/nas/profile":                   s.saveNASProfile,
		"GET /api/firewall/reports":              s.firewallReports,
		"GET /api/firewall/packets":              s.packets,
		"GET /api/firewall/packets/totals":       s.packetTotals,
		"GET /api/firewall/log":                  s.firewallLines,
		"GET /api/ups":                           s.upsInfo,
		"PUT /api/ups":                           s.connectUPS,
		"DELETE /api/ups":                        s.disconnectUPS,
		"GET /api/websites":                      s.websites,
		"POST /api/websites":                     s.addWebsite,
		"PUT /api/websites/{website}":            s.changeWebsite,
		"DELETE /api/websites/{website}":         s.removeWebsite,

		"PUT /api/alerts/mute":                   s.muteAlert,
		"DELETE /api/alerts/mute":                s.unmuteAlert,
		"GET /api/alerts/settings":               s.alertSettings,
		"PUT /api/alerts/settings":               s.saveAlertSettings,
		"POST /api/alerts/targets":               s.addAlertTarget,
		"PUT /api/alerts/targets/{target}":       s.changeAlertTarget,
		"DELETE /api/alerts/targets/{target}":    s.removeAlertTarget,
		"POST /api/alerts/targets/{target}/test": s.testAlertTarget,
		"PUT /api/alerts/heartbeat":              s.saveHeartbeat,

		"GET /api/icons":            s.searchIcons,
		"POST /api/icons":           s.uploadIcon,
		"PUT /api/release":          s.saveUpdateChoice,
		"POST /api/release/check":   s.checkRelease,
		"GET /api/images":           s.imageUpdates,
		"PUT /api/images":           s.saveImageUpdates,
		"POST /api/images/check":    s.checkImages,
		"POST /api/release/install": s.installRelease,
	}
	visible = map[string]http.HandlerFunc{
		"GET /api/live":                   s.live,
		"GET /api/hosts/{host}/history":   s.hostHistory,
		"GET /api/hosts/{host}/system":    s.system,
		"GET /api/hosts/{host}/tasks":     s.hostTasks,
		"GET /api/hosts/{host}/backups":   s.backups,
		"GET /api/hosts/{host}/updates":   s.updates,
		"GET /api/nas/{server}/backups":   s.withNAS(s.nasBackups),
		"GET /api/guests/{guest}":         s.guest,
		"GET /api/guests/{guest}/history": s.guestHistory,
		"GET /api/firewall/devices":       s.seenDevices,
		"GET /api/ups/cuts":               s.powerCuts,
		"GET /api/history":                s.course,
		"GET /api/history/moments":        s.moments,
		"GET /api/history/size":           s.historySize,
		"GET /api/alerts":                 s.pastAlerts,
		"GET /api/release":                s.release,
	}
	return own, visible
}

// headers limits what the page may load and who may embed it.
func headers(next http.Handler) http.Handler {
	policy := strings.Join([]string{
		"default-src 'self'",
		"img-src 'self' data: blob:",
		"connect-src 'self' blob:",
		"style-src 'self' 'unsafe-inline'",
		"object-src 'none'",
		"base-uri 'none'",
		"form-action 'self'",
		"frame-ancestors 'none'",
	}, "; ")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()
		header.Set("Content-Security-Policy", policy)
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("X-Frame-Options", "DENY")
		header.Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

type failure struct {
	Error string `json:"error"`
}

func (s *Server) reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		s.Log.Debug("sending a reply", "error", err)
	}
}

// result sends a value or explains why there is none.
func (s *Server) result(w http.ResponseWriter, value any, err error) {
	switch {
	case err == nil:
		s.reply(w, http.StatusOK, value)
	case errors.Is(err, context.Canceled):
	case errors.Is(err, monitor.ErrUnknownGuest), errors.Is(err, monitor.ErrUnknownServer):
		s.reply(w, http.StatusNotFound, failure{err.Error()})
	case errors.Is(err, monitor.ErrUnknownRange):
		s.reply(w, http.StatusBadRequest, failure{err.Error()})
	case errors.Is(err, monitor.ErrNotReady):
		s.reply(w, http.StatusServiceUnavailable, failure{err.Error()})
	case errors.Is(err, proxmox.ErrForbidden):
		s.reply(w, http.StatusBadGateway, failure{proxmox.ErrForbidden.Error()})
	default:
		s.Log.Warn("request to Proxmox failed", "error", err)
		s.reply(w, http.StatusBadGateway, failure{"Proxmox did not answer"})
	}
}

// withHost finds the server named in the address.
func (s *Server) withHost(w http.ResponseWriter, r *http.Request, next func(watched *monitor.Monitor, node string) (any, error)) {
	watched, node, err := s.Monitor.Host(r.PathValue("host"))
	if err != nil {
		s.result(w, nil, err)
		return
	}
	value, err := next(watched, node)
	s.result(w, value, err)
}

func (s *Server) hostHistory(w http.ResponseWriter, r *http.Request) {
	s.withHost(w, r, func(watched *monitor.Monitor, node string) (any, error) {
		return watched.HostHistory(r.Context(), node, r.URL.Query().Get("range"))
	})
}

func (s *Server) system(w http.ResponseWriter, r *http.Request) {
	s.withHost(w, r, func(watched *monitor.Monitor, node string) (any, error) { return watched.System(r.Context(), node) })
}

func (s *Server) hostTasks(w http.ResponseWriter, r *http.Request) {
	s.withHost(w, r, func(watched *monitor.Monitor, node string) (any, error) {
		return watched.HostTasks(r.Context(), node, r.URL.Query().Get("failed") == "true")
	})
}

func (s *Server) taskLog(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("task")
	if !taskID.MatchString(id) {
		s.reply(w, http.StatusBadRequest, failure{"unknown task"})
		return
	}
	guest, _ := strconv.Atoi(r.URL.Query().Get("guest"))
	s.withHost(w, r, func(watched *monitor.Monitor, _ string) (any, error) { return watched.TaskLog(r.Context(), id, guest) })
}

func (s *Server) journal(w http.ResponseWriter, r *http.Request) {
	s.withHost(w, r, func(watched *monitor.Monitor, node string) (any, error) { return watched.Journal(r.Context(), node) })
}

func (s *Server) backups(w http.ResponseWriter, r *http.Request) {
	s.withHost(w, r, func(watched *monitor.Monitor, node string) (any, error) { return watched.Backups(node) })
}

func (s *Server) updates(w http.ResponseWriter, r *http.Request) {
	s.withHost(w, r, func(watched *monitor.Monitor, node string) (any, error) { return watched.Updates(node) })
}

func (s *Server) seenDevices(w http.ResponseWriter, _ *http.Request) {
	s.result(w, s.Monitor.SeenDevices(), nil)
}

// withGuest finds the guest named in the address.
func (s *Server) withGuest(w http.ResponseWriter, r *http.Request, next func(watched *monitor.Monitor, id int) (any, error)) {
	guest, err := monitor.ParseGuest(r.PathValue("guest"))
	if err != nil {
		s.result(w, nil, err)
		return
	}
	watched, err := s.Monitor.Guest(guest)
	if err != nil {
		s.result(w, nil, err)
		return
	}
	value, err := next(watched, guest.Guest)
	s.result(w, value, err)
}

func (s *Server) guest(w http.ResponseWriter, r *http.Request) {
	s.withGuest(w, r, func(watched *monitor.Monitor, id int) (any, error) { return watched.GuestDetails(r.Context(), id) })
}

func (s *Server) guestHistory(w http.ResponseWriter, r *http.Request) {
	s.withGuest(w, r, func(watched *monitor.Monitor, id int) (any, error) {
		return watched.GuestHistory(r.Context(), id, r.URL.Query().Get("range"))
	})
}

func (s *Server) guestTasks(w http.ResponseWriter, r *http.Request) {
	s.withGuest(w, r, func(watched *monitor.Monitor, id int) (any, error) { return watched.GuestTasks(r.Context(), id) })
}

// Listen serves until the context ends.
func Listen(ctx context.Context, address string, handler http.Handler) error {
	server := &http.Server{
		Addr:              address,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       readTimeout,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    32 << 10,
	}
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		<-ctx.Done()
		grace, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		server.Shutdown(grace)
	}()
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	<-stopped
	return nil
}
