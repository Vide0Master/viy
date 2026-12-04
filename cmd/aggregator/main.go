// Command aggregator receives data from Viy agents.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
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
	"viy/internal/pki"
	"viy/internal/wire"
)

const freshSpan = 5 * time.Minute

func main() {
	grpcAddr := flag.String("grpc", ":9443", "address agents connect to")
	httpAddr := flag.String("http", "127.0.0.1:8080", "admin panel address")
	dataDir := flag.String("data", "./data", "directory for the certificate and database")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, *grpcAddr, *httpAddr, *dataDir); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, grpcAddr, httpAddr, dataDir string) error {
	cert, fingerprint, err := pki.LoadOrCreate(dataDir)
	if err != nil {
		return err
	}
	grpcListener, err := net.Listen("tcp", grpcAddr)
	if err != nil {
		return err
	}
	defer grpcListener.Close()
	httpListener, err := net.Listen("tcp", httpAddr)
	if err != nil {
		return err
	}
	defer httpListener.Close()

	database, err := db.Open(filepath.Join(dataDir, "viy.db"))
	if err != nil {
		return err
	}
	defer database.Close()
	admin, err := auth.New(database, dataDir, time.Now)
	if err != nil {
		return err
	}
	names, err := database.Agents(ctx)
	if err != nil {
		return err
	}
	store := metrics.NewStore(freshSpan)
	h := hub.New(store, database.LookupToken, names, time.Now)
	agentServer := grpc.NewServer(
		grpc.Creds(credentials.NewServerTLSFromCert(&cert)),
		grpc.KeepaliveEnforcementPolicy(keepalive.EnforcementPolicy{MinTime: wire.KeepaliveTime / 2}),
		// Probes quiet agents, so vanished ones do not hold their streams open.
		grpc.KeepaliveParams(keepalive.ServerParameters{Time: 30 * time.Second, Timeout: 10 * time.Second}),
	)
	viyv1.RegisterAgentServiceServer(agentServer, h)
	web := &http.Server{Handler: api.New(api.Options{DB: database, Auth: admin, Hub: h, Store: store, Server: grpcAddr, Fingerprint: fingerprint}), ReadHeaderTimeout: 10 * time.Second}

	fmt.Println("certificate fingerprint:", fingerprint)
	log.Printf("agents on %s, HTTP on http://%s", grpcListener.Addr(), httpListener.Addr())
	failed := make(chan error, 2)
	go func() { failed <- agentServer.Serve(grpcListener) }()
	go func() { failed <- web.Serve(httpListener) }()
	defer agentServer.Stop()
	defer web.Close()
	select {
	case <-ctx.Done():
		return nil
	case err := <-failed:
		return err
	}
}
