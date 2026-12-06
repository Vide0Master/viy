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

// errRedial ends a session whose address or key is no longer the one in force.
var errRedial = errors.New("settings changed")

type Collector func(context.Context) ([]*viyv1.Sample, error)

// Run collects and delivers metrics until ctx ends. Connection failures are
// logged and retried; only an unusable config returns early.
func Run(ctx context.Context, cfg config.Config, collect Collector) error {
	opts, err := dialOptions(cfg)
	if err != nil {
		return err
	}
	probe, err := grpc.NewClient(cfg.Server, opts...)
	if err != nil {
		return fmt.Errorf("server %q: %w", cfg.Server, err)
	}
	_ = probe.Close()

	// One buffer and scheduler for the whole run: work carries on while the aggregator is away.
	buf := NewBuffer(bufferBatches)
	ctx, cancel := context.WithCancel(ctx)
	r := newRunner(ctx, cfg, collect, buf)
	defer r.close()
	defer cancel()

	backoff := minBackoff
	for ctx.Err() == nil {
		// A fresh connection per attempt keeps this loop the only backoff.
		outcome := "failed"
		err := session(ctx, r, func() { backoff, outcome = minBackoff, "lost" })
		r.release()
		if ctx.Err() != nil {
			break
		}
		if errors.Is(err, errRedial) {
			backoff = minBackoff
			continue
		}
		log.Printf("connection to %s %s: %v; retrying in %s", r.config().Server, outcome, err, backoff)
		select {
		case <-ctx.Done():
		case <-r.redial: // the owner changed where to go
			backoff = minBackoff
			continue
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, maxBackoff)
	}
	return ctx.Err()
}

func dialOptions(cfg config.Config) ([]grpc.DialOption, error) {
	tlsCfg, err := pki.ClientConfig(cfg.Fingerprint)
	if err != nil {
		return nil, err
	}
	return []grpc.DialOption{
		grpc.WithTransportCredentials(credentials.NewTLS(tlsCfg)),
		grpc.WithKeepaliveParams(keepalive.ClientParameters{Time: wire.KeepaliveTime, Timeout: 10 * time.Second}),
	}, nil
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

// open connects and greets: it returns only once the aggregator has welcomed the agent.
// The stream ends with ctx or when close is called.
func open(ctx context.Context, cfg config.Config, state *viyv1.SettingsState) (stream grpc.BidiStreamingClient[viyv1.AgentMessage, viyv1.ServerMessage], name string, hangUp func(), err error) {
	opts, err := dialOptions(cfg)
	if err != nil {
		return nil, "", nil, err
	}
	conn, err := grpc.NewClient(cfg.Server, opts...)
	if err != nil {
		return nil, "", nil, err
	}
	ctx, cancel := context.WithCancelCause(ctx)
	hangUp = func() { cancel(nil); _ = conn.Close() }
	welcome := time.AfterFunc(welcomeTimeout, func() { cancel(errNoWelcome) })
	defer welcome.Stop()
	// Without this the timeout would surface as a bare "context canceled".
	fail := func(err error) (grpc.BidiStreamingClient[viyv1.AgentMessage, viyv1.ServerMessage], string, func(), error) {
		if errors.Is(context.Cause(ctx), errNoWelcome) {
			err = errNoWelcome
		}
		hangUp()
		return nil, "", nil, err
	}
	stream, err = viyv1.NewAgentServiceClient(conn).Connect(
		metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+cfg.Token))
	if err != nil {
		return fail(err)
	}
	hostname, _ := os.Hostname()
	hello := &viyv1.Hello{Hostname: hostname, Os: runtime.GOOS, Version: version.Version, UnixMs: now().UnixMilli(),
		Modules: state.Modules, State: state}
	// A failed Send reports only EOF; the cause comes from Recv.
	if err := stream.Send(&viyv1.AgentMessage{Msg: &viyv1.AgentMessage_Hello{Hello: hello}}); err != nil && !errors.Is(err, io.EOF) {
		return fail(err)
	}
	first, err := stream.Recv()
	if err != nil {
		return fail(err)
	}
	if first.GetWelcome() == nil {
		return fail(errors.New("server did not send welcome"))
	}
	if !welcome.Stop() {
		return fail(errNoWelcome)
	}
	return stream, first.GetWelcome().AgentName, hangUp, nil
}

// try tells whether an aggregator would take this agent with these settings.
func try(ctx context.Context, cfg config.Config, state *viyv1.SettingsState) error {
	_, _, hangUp, err := open(ctx, cfg, state)
	if err == nil {
		hangUp()
	}
	return err
}

func session(ctx context.Context, r *runner, connected func()) error {
	// What was pending belongs to the session before: this one starts from the present.
	select {
	case <-r.redial:
	default:
	}
	select {
	case <-r.changed:
	default:
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cfg := r.config()
	stream, name, hangUp, err := open(ctx, cfg, r.state())
	if err != nil {
		return err
	}
	defer hangUp()
	connected()
	log.Printf("connected to %s as %s", cfg.Server, name)

	lost := make(chan error, 1)
	received := make(chan struct{})
	// Nothing of this session may still be obeyed once it is over.
	defer func() { hangUp(); <-received }()
	go func() {
		defer close(received)
		for {
			m, err := stream.Recv()
			if err != nil {
				lost <- err
				return
			}
			if a := m.GetAck(); a != nil {
				r.buf.Ack(a.Seq)
			}
			if list := m.GetCheckList(); list != nil {
				r.setChecks(list.Checks)
			}
			if s := m.GetSettings(); s != nil {
				r.dictate(s)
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
		for _, b := range r.buf.After(sent) {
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
		case <-r.redial:
			return errRedial
		case <-r.changed:
			if err := send(&viyv1.AgentMessage{Msg: &viyv1.AgentMessage_SettingsState{SettingsState: r.state()}}); err != nil {
				return err
			}
		case <-r.buf.pushed:
		case <-heartbeat.C:
			if err := send(&viyv1.AgentMessage{Msg: &viyv1.AgentMessage_Heartbeat{Heartbeat: &viyv1.Heartbeat{}}}); err != nil {
				return err
			}
		}
	}
}
