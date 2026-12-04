// Command aggregator receives data from Viy agents.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/keepalive"

	viyv1 "viy/gen/viy/v1"
	"viy/internal/aggregator/api"
	"viy/internal/aggregator/hub"
	"viy/internal/aggregator/metrics"
	"viy/internal/pki"
	"viy/internal/wire"
)

const (
	freshSpan      = 5 * time.Minute
	minTokenLength = 16
)

type list []string

func (l *list) String() string     { return strings.Join(*l, ",") }
func (l *list) Set(v string) error { *l = append(*l, v); return nil }

// parseAgents turns name=token pairs into a token -> name map.
// shortcut: tokens come from flags and are visible in the process list, until SQLite (plan 4).
func parseAgents(pairs []string) (map[string]string, error) {
	if len(pairs) == 0 {
		return nil, errors.New("at least one --agent name=token is required")
	}
	tokens := map[string]string{}
	names := map[string]bool{}
	for _, pair := range pairs {
		name, token, found := strings.Cut(pair, "=")
		switch {
		case !found || name == "":
			return nil, errors.New("--agent must be name=token")
		case len(token) < minTokenLength:
			return nil, fmt.Errorf("agent %q: token must be at least %d characters", name, minTokenLength)
		case tokens[token] != "":
			return nil, fmt.Errorf("agents %q and %q share a token", tokens[token], name)
		case names[name]:
			return nil, fmt.Errorf("agent %q is listed twice", name)
		}
		tokens[token], names[name] = name, true
	}
	return tokens, nil
}

func main() {
	var agents list
	grpcAddr := flag.String("grpc", ":9443", "address agents connect to")
	httpAddr := flag.String("http", "127.0.0.1:8080", "HTTP API address (no authentication yet: keep it local)")
	dataDir := flag.String("data", "./data", "directory for the certificate")
	flag.Var(&agents, "agent", "name=token of an agent, repeatable")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, agents, *grpcAddr, *httpAddr, *dataDir); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, agents []string, grpcAddr, httpAddr, dataDir string) error {
	tokens, err := parseAgents(agents)
	if err != nil {
		return err
	}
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

	store := metrics.NewStore(freshSpan)
	names := make([]string, 0, len(tokens))
	for _, name := range tokens {
		names = append(names, name)
	}
	lookup := func(_ context.Context, token string) (string, bool, error) {
		name, ok := tokens[token]
		return name, ok, nil
	}
	h := hub.New(store, lookup, names, time.Now)
	agentServer := grpc.NewServer(
		grpc.Creds(credentials.NewServerTLSFromCert(&cert)),
		grpc.KeepaliveEnforcementPolicy(keepalive.EnforcementPolicy{MinTime: wire.KeepaliveTime / 2}),
		// Probes quiet agents, so vanished ones do not hold their streams open.
		grpc.KeepaliveParams(keepalive.ServerParameters{Time: 30 * time.Second, Timeout: 10 * time.Second}),
	)
	viyv1.RegisterAgentServiceServer(agentServer, h)
	web := &http.Server{Handler: api.New(h, store), ReadHeaderTimeout: 10 * time.Second}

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
