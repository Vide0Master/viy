package link

import (
	"context"
	"net"
	"slices"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"

	viyv1 "github.com/Vide0Master/viy/gen/viy/v1"
	"github.com/Vide0Master/viy/internal/agent/config"
)

// checker is an aggregator that hands out one check list and keeps what comes back.
type checker struct {
	viyv1.UnimplementedAgentServiceServer
	list []*viyv1.CheckSpec

	mu      sync.Mutex
	hellos  int
	modules []string
	results []*viyv1.CheckResult
}

func (c *checker) Connect(s grpc.BidiStreamingServer[viyv1.AgentMessage, viyv1.ServerMessage]) error {
	first, err := s.Recv()
	if err != nil {
		return err
	}
	c.mu.Lock()
	c.hellos++
	c.modules = first.GetHello().GetModules()
	c.mu.Unlock()
	for _, m := range []*viyv1.ServerMessage{
		{Msg: &viyv1.ServerMessage_Welcome{Welcome: &viyv1.Welcome{AgentName: "alpha"}}},
		{Msg: &viyv1.ServerMessage_CheckList{CheckList: &viyv1.CheckList{Checks: c.list}}},
	} {
		if err := s.Send(m); err != nil {
			return err
		}
	}
	for {
		m, err := s.Recv()
		if err != nil {
			return err
		}
		if b := m.GetBatch(); b != nil {
			c.mu.Lock()
			c.results = append(c.results, b.Results...)
			c.mu.Unlock()
			if err := s.Send(&viyv1.ServerMessage{Msg: &viyv1.ServerMessage_Ack{Ack: &viyv1.Ack{Seq: b.Seq}}}); err != nil {
				return err
			}
		}
	}
}

func (c *checker) seen() ([]string, []*viyv1.CheckResult) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.modules, slices.Clone(c.results)
}

func (c *checker) start(t *testing.T, s *server) *grpc.Server {
	t.Helper()
	ln, err := net.Listen("tcp", s.addr)
	if err != nil {
		t.Fatal(err)
	}
	g := grpc.NewServer(grpc.Creds(credentials.NewServerTLSFromCert(&s.cert)))
	viyv1.RegisterAgentServiceServer(g, c)
	go func() { _ = g.Serve(ln) }()
	t.Cleanup(g.Stop)
	return g
}

func runChecks(t *testing.T, s *server, enabled bool) {
	t.Helper()
	cfg := config.Config{Server: s.addr, Token: token, Fingerprint: s.fingerprint, Interval: time.Second}
	cfg.Checks.Enabled = enabled
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = Run(ctx, cfg, nil)
	}()
	t.Cleanup(func() { cancel(); <-done })
}

// target accepts TCP connections for the check under test.
func target(t *testing.T) []*viyv1.CheckSpec {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()
	return []*viyv1.CheckSpec{{Id: 5, Revision: 1, Type: "tcp", Target: ln.Addr().String(), IntervalS: 1, TimeoutS: 1}}
}

func waitFor(t *testing.T, within time.Duration, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(within); !ok(); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("timed out")
		}
	}
}

func TestResultsDelivered(t *testing.T) {
	s := newServer(t)
	c := &checker{list: target(t)}
	c.start(t, s)
	runChecks(t, s, true)
	waitFor(t, 10*time.Second, func() bool { _, r := c.seen(); return len(r) >= 2 })
	modules, results := c.seen()
	if r := results[0]; !slices.Contains(modules, "checks") || !r.Ok || r.Id != 5 || r.Revision != 1 || time.Since(time.UnixMilli(r.UnixMs)).Abs() > time.Minute {
		t.Fatal(modules, r)
	}
}

func TestChecksKeepRunningWhileDisconnected(t *testing.T) {
	s := newServer(t)
	c := &checker{list: target(t)}
	g := c.start(t, s)
	runChecks(t, s, true)
	waitFor(t, 10*time.Second, func() bool { _, r := c.seen(); return len(r) >= 1 })
	g.Stop()
	down := time.Now()
	time.Sleep(3 * time.Second)
	up := time.Now()
	c.start(t, s)
	waitFor(t, 40*time.Second, func() bool {
		_, results := c.seen()
		return slices.ContainsFunc(results, func(r *viyv1.CheckResult) bool {
			at := time.UnixMilli(r.UnixMs)
			return at.After(down.Add(500*time.Millisecond)) && at.Before(up.Add(-500*time.Millisecond))
		})
	})
}

func TestDisabledIgnoresList(t *testing.T) {
	s := newServer(t)
	c := &checker{list: target(t)}
	c.start(t, s)
	runChecks(t, s, false)
	// With nothing enabled the module list is empty, so wait for the hello itself.
	waitFor(t, 10*time.Second, func() bool { c.mu.Lock(); defer c.mu.Unlock(); return c.hellos > 0 })
	time.Sleep(2 * time.Second)
	if modules, results := c.seen(); slices.Contains(modules, "checks") || len(results) != 0 {
		t.Fatal(modules, results)
	}
}

func TestBufferResults(t *testing.T) {
	b := NewBuffer(10)
	b.Push([]*viyv1.Sample{{Name: "host.cpu.percent"}})
	b.PushResult(&viyv1.CheckResult{Id: 1})
	got := b.After(0)
	if len(got) != 2 || got[1].Seq != 2 || len(got[1].Results) != 1 || len(got[1].Samples) != 0 {
		t.Fatal(got)
	}
}
