// Package link keeps the agent connected to the aggregator.
package link

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"runtime"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/metadata"

	viyv1 "github.com/Vide0Master/viy/gen/viy/v1"
	"github.com/Vide0Master/viy/internal/agent/checks"
	"github.com/Vide0Master/viy/internal/agent/config"
	"github.com/Vide0Master/viy/internal/pki"
	"github.com/Vide0Master/viy/internal/version"
	"github.com/Vide0Master/viy/internal/wire"
)

const (
	bufferBatches  = 7200 // an hour of metrics and as many check results
	heartbeatEvery = 5 * time.Second
	minBackoff     = time.Second
	maxBackoff     = 30 * time.Second
)

var welcomeTimeout = 10 * time.Second // shortened in tests

var errNoWelcome = errors.New("no welcome from the server in time")

type Collector func(context.Context) ([]*viyv1.Sample, error)

// Run collects and delivers metrics until ctx ends. Connection failures are
// logged and retried; only an unusable config returns early.
func Run(ctx context.Context, cfg config.Config, collect Collector) error {
	tlsCfg, err := pki.ClientConfig(cfg.Fingerprint)
	if err != nil {
		return err
	}
	opts := []grpc.DialOption{
		grpc.WithTransportCredentials(credentials.NewTLS(tlsCfg)),
		grpc.WithKeepaliveParams(keepalive.ClientParameters{Time: wire.KeepaliveTime, Timeout: 10 * time.Second}),
	}
	probe, err := grpc.NewClient(cfg.Server, opts...)
	if err != nil {
		return fmt.Errorf("server %q: %w", cfg.Server, err)
	}
	_ = probe.Close()

	buf := NewBuffer(bufferBatches)
	if cfg.Host.Enabled {
		done := make(chan struct{})
		defer func() { <-done }()
		go func() {
			defer close(done)
			gather(ctx, cfg.Interval, collect, buf)
		}()
	}

	// One scheduler for the whole run: checks carry on while the aggregator is away.
	var sched *checks.Scheduler
	if cfg.Checks.Enabled {
		var prober checks.Prober
		if cfg.Docker.Enabled {
			prober.Docker = checks.NewDocker(cfg.Docker.Socket)
		}
		sched = checks.New(ctx, prober.Probe, buf.PushResult, now)
		defer sched.Close()
		if prober.Docker != nil {
			watching := make(chan struct{})
			defer func() { <-watching }()
			go func() {
				defer close(watching)
				prober.Docker.Watch(ctx, sched.Poke)
			}()
		}
	}

	backoff := minBackoff
	for ctx.Err() == nil {
		// A fresh connection per attempt keeps this loop the only backoff.
		outcome := "failed"
		err := session(ctx, cfg, opts, buf, sched, func() { backoff, outcome = minBackoff, "lost" })
		if ctx.Err() != nil {
			break
		}
		log.Printf("connection to %s %s: %v; retrying in %s", cfg.Server, outcome, err, backoff)
		select {
		case <-ctx.Done():
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, maxBackoff)
	}
	return ctx.Err()
}

func gather(ctx context.Context, every time.Duration, collect Collector, buf *Buffer) {
	// Tick in the middle of a second, so timer jitter cannot skip or double one.
	select {
	case <-ctx.Done():
		return
	case <-time.After(now().Truncate(time.Second).Add(1500 * time.Millisecond).Sub(now())):
	}
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		if samples, err := collect(ctx); err != nil {
			log.Printf("collect: %v", err)
		} else {
			at := now().UnixMilli()
			for _, s := range samples {
				s.UnixMs = at
			}
			buf.Push(samples)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func session(ctx context.Context, cfg config.Config, opts []grpc.DialOption, buf *Buffer, sched *checks.Scheduler, connected func()) error {
	conn, err := grpc.NewClient(cfg.Server, opts...)
	if err != nil {
		return err
	}
	defer conn.Close()
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	welcome := time.AfterFunc(welcomeTimeout, func() { cancel(errNoWelcome) })
	// Without this the timeout would surface as a bare "context canceled".
	named := func(err error) error {
		if errors.Is(context.Cause(ctx), errNoWelcome) {
			return errNoWelcome
		}
		return err
	}
	defer welcome.Stop()
	stream, err := viyv1.NewAgentServiceClient(conn).Connect(
		metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+cfg.Token))
	if err != nil {
		return named(err)
	}
	hostname, _ := os.Hostname()
	hello := &viyv1.Hello{Hostname: hostname, Os: runtime.GOOS, Version: version.Version, UnixMs: now().UnixMilli()}
	if cfg.Host.Enabled {
		hello.Modules = []string{"host"}
	}
	if sched != nil {
		hello.Modules = append(hello.Modules, "checks")
	}
	// A failed Send reports only EOF; the cause comes from Recv.
	if err := stream.Send(&viyv1.AgentMessage{Msg: &viyv1.AgentMessage_Hello{Hello: hello}}); err != nil && !errors.Is(err, io.EOF) {
		return named(err)
	}
	first, err := stream.Recv()
	if err != nil {
		return named(err)
	}
	if first.GetWelcome() == nil {
		return errors.New("server did not send welcome")
	}
	welcome.Stop()
	connected()
	log.Printf("connected to %s as %s", cfg.Server, first.GetWelcome().AgentName)

	lost := make(chan error, 1)
	go func() {
		for {
			m, err := stream.Recv()
			if err != nil {
				lost <- err
				return
			}
			if a := m.GetAck(); a != nil {
				buf.Ack(a.Seq)
			}
			if list := m.GetCheckList(); list != nil && sched != nil {
				sched.Set(list.Checks)
			}
		}
	}()

	heartbeat := time.NewTicker(heartbeatEvery)
	defer heartbeat.Stop()
	var sent uint64 // everything unacknowledged is sent again on a new stream
	send := func(m *viyv1.AgentMessage) error {
		if err := stream.Send(m); err != nil {
			if errors.Is(err, io.EOF) {
				return <-lost
			}
			return err
		}
		return nil
	}
	for {
		for _, b := range buf.After(sent) {
			if err := send(&viyv1.AgentMessage{Msg: &viyv1.AgentMessage_Batch{Batch: b}}); err != nil {
				return err
			}
			sent = b.Seq
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-lost:
			return err
		case <-buf.pushed:
		case <-heartbeat.C:
			if err := send(&viyv1.AgentMessage{Msg: &viyv1.AgentMessage_Heartbeat{Heartbeat: &viyv1.Heartbeat{}}}); err != nil {
				return err
			}
		}
	}
}
