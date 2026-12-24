// Command magirack shows Proxmox servers as a live 3D server rack.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/Mati-l33t/magirack/internal/alerts"
	"github.com/Mati-l33t/magirack/internal/auth"
	"github.com/Mati-l33t/magirack/internal/config"
	"github.com/Mati-l33t/magirack/internal/control"
	"github.com/Mati-l33t/magirack/internal/history"
	"github.com/Mati-l33t/magirack/internal/icons"
	"github.com/Mati-l33t/magirack/internal/images"
	"github.com/Mati-l33t/magirack/internal/logbook"
	"github.com/Mati-l33t/magirack/internal/monitor"
	"github.com/Mati-l33t/magirack/internal/nut"
	"github.com/Mati-l33t/magirack/internal/omv"
	"github.com/Mati-l33t/magirack/internal/registry"
	"github.com/Mati-l33t/magirack/internal/sensors"
	"github.com/Mati-l33t/magirack/internal/server"
	"github.com/Mati-l33t/magirack/internal/snmp"
	"github.com/Mati-l33t/magirack/internal/store"
	"github.com/Mati-l33t/magirack/internal/update"
	"github.com/Mati-l33t/magirack/web"
)

const usage = `Usage: magirack [-config file] [command]

Commands:
  serve        run the web app (default)
  setup-code   show the code for choosing the first password
  reset-login  remove the password and sign everyone out
  update       install the newest release, needs root
  health       check whether the web app answers
  licenses     print the licenses of the software in this program
  version      print the version
`

// progressVariable names the file in which the updater writes its progress.
// The app offers updates only when it is set.
const progressVariable = "MAGIRACK_UPDATE_PROGRESS"

const (
	healthTimeout = 5 * time.Second
	// startTime is more than the app needs to start.
	startTime = 10 * time.Second
)

func main() {
	path := flag.String("config", config.DefaultPath, "configuration file")
	flag.Usage = func() {
		fmt.Fprint(flag.CommandLine.Output(), usage, "\nOptions:\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	if err := run(*path, flag.Arg(0)); err != nil {
		fmt.Fprintln(os.Stderr, "magirack:", err)
		os.Exit(1)
	}
}

func run(path, command string) error {
	settings, err := config.Load(path)
	if err != nil {
		return err
	}
	switch command {
	case "", "serve":
		return serve(settings)
	case "setup-code":
		return printSetupCode(settings)
	case "reset-login":
		return resetLogin(settings)
	case "update":
		return install(settings)
	case "health":
		return health(settings)
	case "licenses":
		return printLicenses()
	case "version":
		fmt.Println(web.Version())
		return nil
	default:
		return fmt.Errorf("unknown command %q", command)
	}
}

func serve(settings config.Config) error {
	log := slog.New(slog.NewTextHandler(os.Stdout, nil))
	version, err := update.ParseVersion(web.Version())
	if err != nil {
		return err
	}
	database, err := store.Open(settings.DataDir)
	if err != nil {
		return err
	}
	defer database.Close()
	login := auth.New(database)
	code, err := login.SetupCode()
	if err != nil {
		return err
	}
	devices, err := savedDevices(database)
	if err != nil {
		return err
	}
	book, err := logbook.New(database, log)
	if err != nil {
		return err
	}
	devices.NASLog = book
	apps, err := images.NewChecker(registry.NewClient(), database, log)
	if err != nil {
		return err
	}
	devices.Images = apps
	profiles, err := database.Profiles()
	if err != nil {
		return err
	}
	signs, err := database.Signs()
	if err != nil {
		return err
	}
	if code != "" {
		log.Info("no password yet, open the app and enter the setup code", "code", code)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	library := icons.NewLibrary(database)
	sender, err := alerts.NewSender(database, log)
	if err != nil {
		return err
	}
	watch, err := alerts.NewWatch(database, sender, log)
	if err != nil {
		return err
	}
	sender.Start(watch.Alive)
	defer sender.Close()
	recorder := history.NewRecorder(database, log)
	defer recorder.Close()
	power, err := logbook.NewPower(database, log)
	if err != nil {
		return err
	}
	service, err := monitor.NewService(devices, library, sensors.Reader{Root: "/sys"}, profiles, signs, database, log, watch.Observe, recorder.Observe, power.Observe)
	if err != nil {
		return err
	}
	defer service.Close()
	apps.Start()
	defer apps.Close()
	_, rules := watch.Options()
	service.SetRules(rules)
	updates := update.NewChecker(version, updatePaths(settings), database, log)
	go updates.Run(ctx)

	app := &server.Server{
		Auth:        login,
		Monitor:     service,
		Store:       database,
		Icons:       library,
		Control:     control.New(login, database, service, log),
		Updates:     updates,
		Images:      apps,
		Alerts:      watch,
		Sender:      sender,
		History:     recorder,
		Logbook:     book,
		FirewallLog: logbook.NewFirewall(database, power, log),
		Power:       power,
		Files:       web.Files(),
		Proxies:     settings.TrustedProxies,
		Isolated:    isolated(),
		Log:         log,
	}
	if err := app.LoadControl(); err != nil {
		return err
	}
	if err := app.LoadProxies(); err != nil {
		return err
	}
	log.Info("listening", "address", settings.Listen)
	return server.Listen(ctx, settings.Listen, app.Handler())
}

func updatePaths(settings config.Config) update.Paths {
	progress := os.Getenv(progressVariable)
	if progress == "" {
		return update.Paths{}
	}
	return update.Paths{Request: filepath.Join(settings.DataDir, "update-request"), Progress: progress}
}

// install runs as root in a service of its own, because the app may not
// replace its own program.
func install(settings config.Config) error {
	progress := os.Getenv(progressVariable)
	if progress == "" {
		return fmt.Errorf("start the update with: systemctl start magirack-update")
	}
	version, err := update.ParseVersion(web.Version())
	if err != nil {
		return err
	}
	program, err := os.Executable()
	if err != nil {
		return err
	}
	health, err := localAddress(settings.Listen)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	installer := &update.Installer{
		Installed: version,
		Program:   program,
		Progress:  progress,
		Health:    health + "/api/session",
		Log:       slog.New(slog.NewTextHandler(os.Stdout, nil)),
	}
	return installer.Run(ctx)
}

// isolated tells whether this is a Docker or Podman container.
func isolated() bool {
	for _, mark := range []string{"/.dockerenv", "/run/.containerenv"} {
		if _, err := os.Stat(mark); err == nil {
			return true
		}
	}
	return false
}

// health fails when the web app does not answer. Docker asks for it regularly.
func health(settings config.Config) error {
	address, err := localAddress(settings.Listen)
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: healthTimeout}
	response, err := client.Get(address + "/api/session")
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("the web app answers with error %d", response.StatusCode)
	}
	return nil
}

func printLicenses() error {
	file, err := web.Files().Open("licenses.txt")
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = io.Copy(os.Stdout, file)
	return err
}

// localAddress is where the app answers on this computer.
func localAddress(listen string) (string, error) {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return "", err
	}
	if address, err := netip.ParseAddr(host); host == "" || err == nil && address.IsUnspecified() {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port), nil
}

func savedDevices(database *store.Store) (devices monitor.Devices, err error) {
	if devices.Proxmox, err = database.ProxmoxServers(); err != nil {
		return devices, err
	}
	if devices.NAS, err = savedNAS(database); err != nil {
		return devices, err
	}
	if devices.NASProfiles, err = database.NASProfiles(); err != nil {
		return devices, err
	}
	if devices.Firewall, err = savedSNMP(database, server.FirewallSetting); err != nil {
		return devices, err
	}
	if devices.FirewallReports, err = server.ReportsExpected(database); err != nil {
		return devices, err
	}
	if devices.Switch, err = savedSNMP(database, server.SwitchSetting); err != nil {
		return devices, err
	}
	devices.UPS, err = savedUPS(database)
	return devices, err
}

// savedSNMP returns nil when the device has not been connected yet.
func savedSNMP(database *store.Store, setting string) (*snmp.Connection, error) {
	var connection snmp.Connection
	found, err := database.Setting(setting, &connection)
	if err != nil || !found {
		return nil, err
	}
	return &connection, nil
}

// savedUPS returns nil when no UPS is read from NUT.
func savedUPS(database *store.Store) (*nut.Connection, error) {
	var connection nut.Connection
	found, err := database.Setting(server.UPSSetting, &connection)
	if err != nil || !found {
		return nil, err
	}
	return &connection, nil
}

// savedNAS returns nil when no OpenMediaVault server has been connected yet.
func savedNAS(database *store.Store) (*omv.Client, error) {
	var connection omv.Connection
	found, err := database.Setting(server.NASSetting, &connection)
	if err != nil || !found {
		return nil, err
	}
	var key string
	if _, err := database.Setting(server.NASKeySetting, &key); err != nil {
		return nil, err
	}
	return omv.New(connection, key)
}

// openAsOwner opens the database of the service. Files that root creates next to
// it would lock the service out, so root becomes the owner of the database first.
func openAsOwner(settings config.Config) (*store.Store, error) {
	info, err := os.Stat(store.Path(settings.DataDir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, errors.New("MagiRack has to run once before that")
	}
	if err != nil {
		return nil, err
	}
	if owner, known := info.Sys().(*syscall.Stat_t); known && os.Geteuid() == 0 && owner.Uid != 0 {
		if err := errors.Join(syscall.Setgroups(nil), syscall.Setgid(int(owner.Gid)), syscall.Setuid(int(owner.Uid))); err != nil {
			return nil, err
		}
	}
	return store.Open(settings.DataDir)
}

// waitForStart gives a service that was started just now the time to create its database.
func waitForStart(settings config.Config) {
	for began := time.Now(); time.Since(began) < startTime; time.Sleep(startTime / 40) {
		info, err := os.Stat(store.Path(settings.DataDir))
		if err == nil && time.Since(info.ModTime()) > startTime || health(settings) == nil {
			return
		}
	}
}

// printSetupCode prints the code alone, because the installer reads it as well.
func printSetupCode(settings config.Config) error {
	waitForStart(settings)
	database, err := openAsOwner(settings)
	if err != nil {
		return err
	}
	defer database.Close()
	code, err := auth.New(database).SetupCode()
	if err != nil {
		return err
	}
	if code == "" {
		return errors.New("there is a password already, reset-login removes it")
	}
	fmt.Println(code)
	return nil
}

func resetLogin(settings config.Config) error {
	database, err := openAsOwner(settings)
	if err != nil {
		return err
	}
	defer database.Close()
	if err := database.DeleteAccount(); err != nil {
		return err
	}
	code, err := auth.New(database).SetupCode()
	if err != nil {
		return err
	}
	fmt.Println("The password is removed. Reload MagiRack and choose a new one with this setup code:", code)
	return nil
}
