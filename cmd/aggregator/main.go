// Command aggregator receives data from Viy agents.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/keepalive"

	viyv1 "github.com/Vide0Master/viy/gen/viy/v1"
	"github.com/Vide0Master/viy/internal/aggregator/api"
	"github.com/Vide0Master/viy/internal/aggregator/auth"
	"github.com/Vide0Master/viy/internal/aggregator/checklog"
	"github.com/Vide0Master/viy/internal/aggregator/db"
	"github.com/Vide0Master/viy/internal/aggregator/history"
	"github.com/Vide0Master/viy/internal/aggregator/hub"
	"github.com/Vide0Master/viy/internal/aggregator/issues"
	"github.com/Vide0Master/viy/internal/aggregator/metrics"
	"github.com/Vide0Master/viy/internal/aggregator/monitor"
	"github.com/Vide0Master/viy/internal/aggregator/notify"
	"github.com/Vide0Master/viy/internal/aggregator/subscribe"
	"github.com/Vide0Master/viy/internal/aggregator/updates"
	"github.com/Vide0Master/viy/internal/pki"
	"github.com/Vide0Master/viy/internal/version"
	"github.com/Vide0Master/viy/internal/wire"
	"github.com/Vide0Master/viy/web"
)

const freshSpan = 5 * time.Minute

type options struct {
	grpc, web, data, publicAddress string
	trustedProxies                 []string
	resetAdmin                     bool
}

// newWebServer limits how long a client may take to send. There is no write
// timeout: the live stream stays open.
func newWebServer(h http.Handler) *http.Server {
	return &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout: 30 * time.Second, IdleTimeout: 2 * time.Minute}
}

// housekeep keeps a copy of the database for each of the last days and forgets
// what has expired; history ages out in the recorder.
func housekeep(ctx context.Context, d *db.DB, a *auth.Auth, dir string, board *issues.Board) {
	tick := time.NewTicker(time.Hour)
	defer tick.Stop()
	for {
		err := d.Daily(ctx, dir, time.Now())
		if ctx.Err() == nil {
			board.Report("backup", "", err)
			if err != nil {
				log.Printf("backup: %v", err)
			}
		}
		if err := a.Tidy(ctx); err != nil && ctx.Err() == nil {
			log.Printf("cleanup: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// addAgent creates an agent in the data folder and writes its key as lines of .env.
// The aggregator must not be running: it learns the names of agents at its start.
func addAgent(ctx context.Context, data, name string, out io.Writer) error {
	_, fingerprint, err := pki.LoadOrCreate(data)
	if err != nil {
		return err
	}
	database, err := db.Open(filepath.Join(data, "viy.db"))
	if err != nil {
		return err
	}
	defer database.Close()
	token, err := database.CreateAgent(ctx, name)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "VIY_TOKEN=%s\nVIY_FINGERPRINT=%s\n", token, fingerprint)
	return err
}

// publicAddress is what new agents are told to connect to.
func publicAddress(flagValue, grpcAddr, hostname string) (string, error) {
	if flagValue == "" {
		host, port, err := net.SplitHostPort(grpcAddr)
		if err != nil {
			return "", fmt.Errorf("--grpc %q: %w", grpcAddr, err)
		}
		if ip := net.ParseIP(host); host == "" || ip.IsUnspecified() {
			host = hostname
		}
		return net.JoinHostPort(host, port), nil
	}
	host, port, err := net.SplitHostPort(flagValue)
	// Spaces and newlines would break the YAML shown to the admin.
	if err != nil || host == "" || port == "" || strings.ContainsAny(flagValue, " \t\r\n#") {
		return "", fmt.Errorf("--public-address must be host:port, got %q", flagValue)
	}
	return flagValue, nil
}

func main() {
	var o options
	flag.StringVar(&o.grpc, "grpc", ":9443", "address agents connect to")
	flag.StringVar(&o.web, "web", "127.0.0.1:8080", "status page address (plain HTTP; put a reverse proxy with HTTPS in front)")
	flag.Func("trusted-proxy", "address or CIDR of the reverse proxy; may be repeated", func(v string) error {
		o.trustedProxies = append(o.trustedProxies, v)
		return nil
	})
	flag.StringVar(&o.data, "data", "./data", "directory for the certificate and database")
	flag.StringVar(&o.publicAddress, "public-address", "", "host:port written into agent configs (default: this host's name)")
	flag.BoolVar(&o.resetAdmin, "reset-admin", false, "remove the admin account so it can be registered again; agents stay")
	newAgent := flag.String("add-agent", "", "create an agent with this name, print its key and exit; stop the aggregator first")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println(version.Version)
		return
	}
	if *newAgent != "" {
		if err := addAgent(context.Background(), o.data, *newAgent, os.Stdout); err != nil {
			log.Fatal(err)
		}
		return
	}
	log.Printf("viy aggregator %s", version.Version)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, o); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, o options) error {
	hostname, err := os.Hostname()
	if err != nil {
		return err
	}
	server, err := publicAddress(o.publicAddress, o.grpc, hostname)
	if err != nil {
		return err
	}
	proxies, err := api.ParseProxies(o.trustedProxies)
	if err != nil {
		return err
	}
	cert, fingerprint, err := pki.LoadOrCreate(o.data)
	if err != nil {
		return err
	}
	grpcListener, err := net.Listen("tcp", o.grpc)
	if err != nil {
		return err
	}
	defer grpcListener.Close()
	httpListener, err := net.Listen("tcp", o.web)
	if err != nil {
		return err
	}
	defer httpListener.Close()

	backups := filepath.Join(o.data, "backups")
	database, err := db.Open(filepath.Join(o.data, "viy.db"))
	if err != nil {
		return err
	}
	defer database.Close()
	if o.resetAdmin {
		if err := auth.Reset(ctx, database); err != nil {
			return err
		}
	}
	admin, err := auth.New(database, o.data, time.Now)
	if err != nil {
		return err
	}
	names, err := database.Agents(ctx)
	if err != nil {
		return err
	}
	store := metrics.NewStore(freshSpan)
	mon := monitor.New(time.Now)
	recorder := history.New(database, time.Now)
	memory := filepath.Join(o.data, "history.gob")
	recorder.Load(memory)
	tracker, err := history.NewTracker(ctx, database, time.Now)
	if err != nil {
		return err
	}
	// Runs after the servers have stopped and before the database closes.
	defer func() {
		if err := recorder.Close(context.Background(), memory); err != nil {
			log.Printf("history: %v", err)
		}
	}()
	mon.Record = func(check int64, at time.Time, ms float64, ok bool) { recorder.Add(db.CheckSeries(check), at, ms, ok) }
	// Told under the monitor's lock, so the write goes on beside it; keeping is rare, once per failure.
	mon.Keep = func(check int64, e checklog.Entry) {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := database.AddCheckLog(ctx, check, e); err != nil {
				log.Printf("check log: %v", err)
			}
		}()
	}
	if err := api.Reload(ctx, database, mon); err != nil {
		return err
	}
	h := hub.New(store, database.LookupToken, names, time.Now, mon)
	h.Dictated = api.Dictated(database)
	h.Address = database.AgentAddress
	h.Record = func(agent, name string, at time.Time, v float64) {
		recorder.Add(db.AgentSeries(agent, name), at, v, true)
	}
	notifier, err := notify.New(ctx, notify.Options{DB: database, Now: time.Now,
		Snapshot: func() monitor.Snapshot { return mon.Snapshot(h.Capable()) }})
	if err != nil {
		return err
	}
	board := &issues.Board{Now: time.Now, Sources: issues.Sources{Agents: h.Agents, Series: store.Series,
		Limits: database.Limits, Telegram: func() string { return notifier.View().LastError }, Started: time.Now(), Version: version.Version},
		Tell: func(ctx context.Context, opened, closed []issues.Issue) error {
			return notifier.SendAdmin(ctx, func(language string) string { return issues.Text(language, opened, closed) })
		}}
	letters := subscribe.New(subscribe.Options{DB: database,
		Mailed: func(err error) { board.Report("mail", "", err) },
		Pushed: func(err error) { board.Report("push", "", err) }})
	agentServer := grpc.NewServer(
		grpc.Creds(credentials.NewServerTLSFromCert(&cert)),
		grpc.KeepaliveEnforcementPolicy(keepalive.EnforcementPolicy{MinTime: wire.KeepaliveTime / 2}),
		// Probes quiet agents, so vanished ones do not hold their streams open.
		grpc.KeepaliveParams(keepalive.ServerParameters{Time: 30 * time.Second, Timeout: 10 * time.Second}),
	)
	viyv1.RegisterAgentServiceServer(agentServer, h)
	panel := web.Dist()
	if _, err := fs.Stat(panel, "index.html"); err != nil {
		log.Print("the admin panel is not built into this binary: run npm --prefix web run build, then build again")
		panel = nil
	}
	webServer := newWebServer(api.New(api.Options{Issues: board, Subscribe: letters, Backups: backups, History: recorder, Changelog: updates.Changelog(), Notify: notifier, DB: database, Auth: admin, Hub: h, Store: store, Monitor: mon,
		Server: server, Fingerprint: fingerprint, Static: panel, TrustedProxies: proxies}))

	fmt.Println("certificate fingerprint:", fingerprint)
	log.Printf("agents on %s, status page on http://%s", grpcListener.Addr(), httpListener.Addr())
	if len(proxies) == 0 {
		log.Print("no --trusted-proxy: signing in works only on this machine, through localhost")
	}
	if secret := admin.SetupSecret(); secret != "" {
		fmt.Printf("no admin yet. setup secret: %s\n(also in %s)\n", secret, admin.SecretPath())
	}
	failed := make(chan error, 2)
	go func() { failed <- agentServer.Serve(grpcListener) }()
	go func() { failed <- webServer.Serve(httpListener) }()
	defer agentServer.Stop()
	defer webServer.Close()
	// Stopped and waited for before the database closes.
	working, stop := context.WithCancel(ctx)
	var jobs sync.WaitGroup
	jobs.Go(func() { notifier.Run(working) })
	jobs.Go(func() { recorder.Run(working) })
	jobs.Go(func() { letters.Run(working) })
	jobs.Go(func() { housekeep(working, database, admin, backups, board) })
	jobs.Go(func() { board.Run(working) })
	jobs.Go(func() { tracker.Run(working, func() monitor.Snapshot { return mon.Snapshot(h.Capable()) }) })
	defer func() {
		stop()
		jobs.Wait()
	}()
	select {
	case <-ctx.Done():
		return nil
	case err := <-failed:
		return err
	}
}
