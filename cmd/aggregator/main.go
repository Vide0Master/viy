// Command aggregator receives data from Viy agents.
package main

import (
	"context"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/keepalive"

	viyv1 "viy/gen/viy/v1"
	"viy/internal/aggregator/api"
	"viy/internal/aggregator/auth"
	"viy/internal/aggregator/db"
	"viy/internal/aggregator/hub"
	"viy/internal/aggregator/metrics"
	"viy/internal/aggregator/monitor"
	"viy/internal/pki"
	"viy/internal/wire"
	"viy/web"
)

const freshSpan = 5 * time.Minute

type options struct {
	grpc, admin, data, publicAddress string
	resetAdmin                       bool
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

func isLoopback(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	return host == "localhost" || ip != nil && ip.IsLoopback()
}

func main() {
	var o options
	flag.StringVar(&o.grpc, "grpc", ":9443", "address agents connect to")
	flag.StringVar(&o.admin, "admin", "127.0.0.1:8080", "admin panel address (plain HTTP: loopback or VPN only)")
	flag.StringVar(&o.data, "data", "./data", "directory for the certificate and database")
	flag.StringVar(&o.publicAddress, "public-address", "", "host:port written into agent configs (default: this host's name)")
	flag.BoolVar(&o.resetAdmin, "reset-admin", false, "remove the admin account so it can be registered again; agents stay")
	flag.Parse()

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
	cert, fingerprint, err := pki.LoadOrCreate(o.data)
	if err != nil {
		return err
	}
	grpcListener, err := net.Listen("tcp", o.grpc)
	if err != nil {
		return err
	}
	defer grpcListener.Close()
	httpListener, err := net.Listen("tcp", o.admin)
	if err != nil {
		return err
	}
	defer httpListener.Close()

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
	defs, err := database.Statuses(ctx)
	if err != nil {
		return err
	}
	groups, err := database.Groups(ctx)
	if err != nil {
		return err
	}
	services, err := database.Services(ctx)
	if err != nil {
		return err
	}
	mon.Load(defs, groups, services)
	h := hub.New(store, database.LookupToken, names, time.Now, mon)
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
	adminServer := &http.Server{Handler: api.New(api.Options{DB: database, Auth: admin, Hub: h, Store: store,
		Server: server, Fingerprint: fingerprint, Static: panel}), ReadHeaderTimeout: 10 * time.Second}

	fmt.Println("certificate fingerprint:", fingerprint)
	log.Printf("agents on %s, admin panel on http://%s", grpcListener.Addr(), httpListener.Addr())
	if !isLoopback(o.admin) {
		log.Print("warning: the admin panel is plain HTTP, reach it over a VPN only")
	}
	if secret := admin.SetupSecret(); secret != "" {
		fmt.Printf("no admin yet. setup secret: %s\n(also in %s)\n", secret, admin.SecretPath())
	}
	failed := make(chan error, 2)
	go func() { failed <- agentServer.Serve(grpcListener) }()
	go func() { failed <- adminServer.Serve(httpListener) }()
	defer agentServer.Stop()
	defer adminServer.Close()
	select {
	case <-ctx.Done():
		return nil
	case err := <-failed:
		return err
	}
}
