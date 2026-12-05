package link

import (
	"context"
	"crypto/tls"
	"maps"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"

	viyv1 "github.com/Vide0Master/viy/gen/viy/v1"
	"github.com/Vide0Master/viy/internal/agent/config"
	"github.com/Vide0Master/viy/internal/aggregator/hub"
	"github.com/Vide0Master/viy/internal/aggregator/metrics"
	"github.com/Vide0Master/viy/internal/pki"
)

const token = "test-token-0123456789"

func seqs(batches []*viyv1.MetricBatch) []uint64 {
	var out []uint64
	for _, b := range batches {
		out = append(out, b.Seq)
	}
	return out
}

func TestBufferDropsOldest(t *testing.T) {
	b := NewBuffer(3)
	for range 5 {
		b.Push(nil)
	}
	if got := seqs(b.After(0)); !slices.Equal(got, []uint64{3, 4, 5}) {
		t.Fatalf("got %v", got)
	}
	if got := seqs(b.After(4)); !slices.Equal(got, []uint64{5}) {
		t.Fatalf("after 4: %v", got)
	}
}

func TestBufferAck(t *testing.T) {
	b := NewBuffer(10)
	for range 3 {
		b.Push(nil)
	}
	b.Ack(2)
	if got := seqs(b.After(0)); !slices.Equal(got, []uint64{3}) {
		t.Fatalf("got %v", got)
	}
}

// recorder is a fake collector that remembers which seconds it produced.
type recorder struct {
	mu      sync.Mutex
	seconds []int64
}

func (r *recorder) collect(context.Context) ([]*viyv1.Sample, error) {
	now := time.Now()
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seconds = append(r.seconds, now.Unix())
	return []*viyv1.Sample{{Name: "m", UnixMs: now.UnixMilli(), Value: 1}}, nil
}

func (r *recorder) snapshot() []int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.seconds)
}

type server struct {
	addr, fingerprint string
	cert              tls.Certificate
	store             *metrics.Store
}

func newServer(t *testing.T) *server {
	t.Helper()
	cert, fp, err := pki.LoadOrCreate(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return &server{addr, fp, cert, metrics.NewStore(5 * time.Minute)}
}

func (s *server) start(t *testing.T) *grpc.Server {
	t.Helper()
	ln, err := net.Listen("tcp", s.addr)
	if err != nil {
		t.Fatal(err)
	}
	g := grpc.NewServer(grpc.Creds(credentials.NewServerTLSFromCert(&s.cert)))
	viyv1.RegisterAgentServiceServer(g, hub.New(s.store, func(_ context.Context, got string) (string, bool, error) { return "alpha", got == token, nil }, []string{"alpha"}, time.Now, nil))
	go func() { _ = g.Serve(ln) }()
	t.Cleanup(g.Stop)
	return g
}

func (s *server) stored() []int64 {
	var out []int64
	for _, p := range s.store.Series("alpha", "m", time.Now()) {
		out = append(out, p.T.Unix())
	}
	return out
}

func run(t *testing.T, s *server, fingerprint string) (*recorder, <-chan error) {
	t.Helper()
	cfg := config.Config{Server: s.addr, Token: token, Fingerprint: fingerprint, Interval: time.Second}
	cfg.Host.Enabled = true
	ctx, cancel := context.WithCancel(context.Background())
	r := &recorder{}
	done := make(chan error, 1)
	finished := make(chan struct{})
	go func() {
		done <- Run(ctx, cfg, r.collect)
		close(finished)
	}()
	t.Cleanup(func() { cancel(); <-finished })
	return r, done
}

// delivered waits until everything collected so far is stored, then checks that
// nothing is missing and nothing appeared in a second that was never collected.
func delivered(t *testing.T, s *server, r *recorder) {
	t.Helper()
	want := r.snapshot()
	deadline := time.Now().Add(40 * time.Second)
	for {
		got := s.stored()
		missing := slices.ContainsFunc(want, func(sec int64) bool { return !slices.Contains(got, sec) })
		if !missing {
			all := map[int64]bool{}
			for _, sec := range r.snapshot() {
				all[sec] = true
			}
			for _, sec := range got {
				if !all[sec] {
					t.Fatalf("stored second %d was never collected: %v", sec, slices.Collect(maps.Keys(all)))
				}
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("missing samples: want %v, got %v", want, got)
		}
		time.Sleep(50 * time.Millisecond)
	}
	for i := 1; i < len(want); i++ {
		if want[i] != want[i-1]+1 {
			t.Fatalf("collection skipped or doubled a second: %v", want)
		}
	}
}

func TestDeliversAfterServerStartsLate(t *testing.T) {
	s := newServer(t)
	r, _ := run(t, s, s.fingerprint)
	time.Sleep(2200 * time.Millisecond)
	if len(r.snapshot()) == 0 {
		t.Fatal("nothing collected while disconnected")
	}
	s.start(t)
	delivered(t, s, r)
}

func TestResendsAfterDrop(t *testing.T) {
	s := newServer(t)
	g := s.start(t)
	r, _ := run(t, s, s.fingerprint)
	time.Sleep(2500 * time.Millisecond)
	g.Stop()
	time.Sleep(2500 * time.Millisecond)
	s.start(t)
	delivered(t, s, r)
}

func TestWrongFingerprintSendsNothing(t *testing.T) {
	s := newServer(t)
	s.start(t)
	_, done := run(t, s, "sha256:"+strings.Repeat("0", 64))
	select {
	case err := <-done:
		t.Fatalf("Run returned: %v", err)
	case <-time.After(3 * time.Second):
	}
	if got := s.stored(); len(got) != 0 {
		t.Fatalf("stored %v", got)
	}
}

func TestMalformedFingerprintIsFatal(t *testing.T) {
	err := Run(context.Background(), config.Config{Server: "127.0.0.1:1", Token: token, Fingerprint: "abc", Interval: time.Second}, nil)
	if err == nil {
		t.Fatal("want error")
	}
}

// An NTP correction moves the wall clock while a stream is open. Sample times
// must stay on the timeline announced in hello, or every later sample is lost.
func TestWallClockJumpDoesNotLoseSamples(t *testing.T) {
	s := newServer(t)
	s.start(t)
	cfg := config.Config{Server: s.addr, Token: token, Fingerprint: s.fingerprint, Interval: time.Second}
	cfg.Host.Enabled = true
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = Run(ctx, cfg, func(context.Context) ([]*viyv1.Sample, error) {
			jumped := time.Now().Add(3 * time.Hour) // what a collector reading the wall clock would see
			return []*viyv1.Sample{{Name: "m", UnixMs: jumped.UnixMilli(), Value: 1}}, nil
		})
	}()
	t.Cleanup(func() { cancel(); <-done })
	for deadline := time.Now().Add(5 * time.Second); len(s.stored()) == 0; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("sample lost after clock jump")
		}
	}
}

type silent struct {
	viyv1.UnimplementedAgentServiceServer
}

func (silent) Connect(s grpc.BidiStreamingServer[viyv1.AgentMessage, viyv1.ServerMessage]) error {
	<-s.Context().Done()
	return nil
}

func TestMissingWelcomeIsNamed(t *testing.T) {
	old := welcomeTimeout
	welcomeTimeout = 500 * time.Millisecond
	t.Cleanup(func() { welcomeTimeout = old })
	s := newServer(t)
	ln, err := net.Listen("tcp", s.addr)
	if err != nil {
		t.Fatal(err)
	}
	g := grpc.NewServer(grpc.Creds(credentials.NewServerTLSFromCert(&s.cert)))
	viyv1.RegisterAgentServiceServer(g, silent{})
	go func() { _ = g.Serve(ln) }()
	t.Cleanup(g.Stop)
	tlsCfg, err := pki.ClientConfig(s.fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	opts := []grpc.DialOption{grpc.WithTransportCredentials(credentials.NewTLS(tlsCfg))}
	err = session(context.Background(), config.Config{Server: s.addr, Token: token}, opts, NewBuffer(1), nil, func() {})
	if err == nil || !strings.Contains(err.Error(), "no welcome") {
		t.Fatalf("err %v", err)
	}
}
