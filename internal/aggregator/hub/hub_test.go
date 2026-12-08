package hub

import (
	"context"
	"errors"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	viyv1 "github.com/Vide0Master/viy/gen/viy/v1"
	"github.com/Vide0Master/viy/internal/aggregator/metrics"
)

const token = "test-token-0123456789"

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

type env struct {
	hub    *Hub
	store  *metrics.Store
	clock  *clock
	client viyv1.AgentServiceClient
}

func setup(t *testing.T) env {
	t.Helper()
	c := &clock{t: time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)}
	store := metrics.NewStore(5 * time.Minute)
	h := New(store, only(token, "alpha"), []string{"alpha"}, c.Now, nil)
	ln := bufconn.Listen(1 << 20)
	srv := grpc.NewServer()
	viyv1.RegisterAgentServiceServer(srv, h)
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(srv.Stop)
	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return ln.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return env{h, store, c, viyv1.NewAgentServiceClient(conn)}
}

type stream = grpc.BidiStreamingClient[viyv1.AgentMessage, viyv1.ServerMessage]

func (e env) open(t *testing.T, tok string) stream {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	s, err := e.client.Connect(metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+tok))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func send(t *testing.T, s stream, m *viyv1.AgentMessage) {
	t.Helper()
	if err := s.Send(m); err != nil {
		t.Fatal(err)
	}
}

func recv(t *testing.T, s stream) *viyv1.ServerMessage {
	t.Helper()
	m, err := s.Recv()
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func hello(at time.Time) *viyv1.AgentMessage {
	return &viyv1.AgentMessage{Msg: &viyv1.AgentMessage_Hello{Hello: &viyv1.Hello{
		Hostname: "box", Os: "linux", Version: "dev", Modules: []string{"host"}, UnixMs: at.UnixMilli()}}}
}

func batch(seq uint64, at time.Time, v float64) *viyv1.AgentMessage {
	return &viyv1.AgentMessage{Msg: &viyv1.AgentMessage_Batch{Batch: &viyv1.MetricBatch{
		Seq: seq, Samples: []*viyv1.Sample{{Name: "host.cpu.percent", UnixMs: at.UnixMilli(), Value: v}}}}}
}

func heartbeat() *viyv1.AgentMessage {
	return &viyv1.AgentMessage{Msg: &viyv1.AgentMessage_Heartbeat{Heartbeat: &viyv1.Heartbeat{}}}
}

func (e env) connect(t *testing.T) stream {
	t.Helper()
	s := e.open(t, token)
	send(t, s, hello(e.clock.Now()))
	if name := recv(t, s).GetWelcome().GetAgentName(); name != "alpha" {
		t.Fatalf("welcome %q", name)
	}
	return s
}

func eventually(t *testing.T, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(3 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("condition not reached")
		}
	}
}

func TestUnknownTokenRejected(t *testing.T) {
	e := setup(t)
	s := e.open(t, "nope")
	_ = s.Send(hello(e.clock.Now()))
	_ = s.Send(batch(1, e.clock.Now(), 1))
	if _, err := s.Recv(); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("err %v", err)
	}
	if got := e.store.Series("alpha", "host.cpu.percent", e.clock.Now()); len(got) != 0 {
		t.Fatalf("stored %v", got)
	}
}

func TestFirstMessageMustBeHello(t *testing.T) {
	e := setup(t)
	s := e.open(t, token)
	send(t, s, batch(1, e.clock.Now(), 1))
	if _, err := s.Recv(); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("err %v", err)
	}
}

func TestIngestAcksAndPublishes(t *testing.T) {
	e := setup(t)
	updates, cancel := e.hub.Subscribe()
	defer cancel()
	s := e.connect(t)
	send(t, s, batch(7, e.clock.Now(), 42))
	if seq := recv(t, s).GetAck().GetSeq(); seq != 7 {
		t.Fatalf("ack %d", seq)
	}
	if got := e.store.Series("alpha", "host.cpu.percent", e.clock.Now()); len(got) != 1 || got[0].V != 42 {
		t.Fatalf("stored %v", got)
	}
	u := <-updates
	if u.Agent != "alpha" || u.Name != "host.cpu.percent" || u.Point.V != 42 || len(updates) != 0 {
		t.Fatalf("update %+v, %d more", u, len(updates))
	}
}

func TestRejectedSamplesAreStillAcked(t *testing.T) {
	e := setup(t)
	s := e.connect(t)
	send(t, s, batch(3, e.clock.Now().Add(-time.Hour), 1))
	if seq := recv(t, s).GetAck().GetSeq(); seq != 3 {
		t.Fatalf("ack %d", seq)
	}
}

func TestClockSkewCorrected(t *testing.T) {
	e := setup(t)
	agentNow := e.clock.Now().Add(-3 * time.Hour)
	s := e.open(t, token)
	send(t, s, hello(agentNow))
	recv(t, s)
	send(t, s, batch(1, agentNow, 1))
	recv(t, s)
	got := e.store.Series("alpha", "host.cpu.percent", e.clock.Now())
	if len(got) != 1 || !got[0].T.Equal(e.clock.Now()) {
		t.Fatalf("stored %v", got)
	}
}

func TestOfflineAfterSilence(t *testing.T) {
	e := setup(t)
	if a := e.hub.Agents(); len(a) != 1 || a[0].Name != "alpha" || a[0].Online {
		t.Fatalf("never seen agent: %+v", a)
	}
	e.connect(t)
	e.clock.Advance(14 * time.Second)
	if a := e.hub.Agents()[0]; !a.Online || a.Hostname != "box" {
		t.Fatalf("at +14s: %+v", a)
	}
	e.clock.Advance(time.Second)
	if e.hub.Agents()[0].Online {
		t.Fatal("still online at +15s")
	}
}

func TestOldStreamClosingKeepsOnline(t *testing.T) {
	e := setup(t)
	first := e.connect(t)
	second := e.connect(t)
	e.clock.Advance(20 * time.Second)
	if err := first.CloseSend(); err != nil {
		t.Fatal(err)
	}
	if _, err := first.Recv(); err != io.EOF {
		t.Fatalf("close: %v", err)
	}
	send(t, second, heartbeat())
	eventually(t, func() bool { return e.hub.Agents()[0].Online })
}

func TestSlowSubscriberDoesNotBlock(t *testing.T) {
	e := setup(t)
	_, cancel := e.hub.Subscribe()
	defer cancel()
	s := e.connect(t)
	go func() {
		for i := 1; i <= 1000; i++ {
			if s.Send(batch(uint64(i), e.clock.Now(), 1)) != nil {
				return
			}
		}
	}()
	for i := 1; i <= 1000; i++ {
		if seq := recv(t, s).GetAck().GetSeq(); seq != uint64(i) {
			t.Fatalf("ack %d, want %d", seq, i)
		}
	}
}

// Network delay on hello must not move samples into another second, or a
// resend after reconnect would duplicate them.
func TestSmallDelayDoesNotShiftSeconds(t *testing.T) {
	e := setup(t)
	s := e.open(t, token)
	send(t, s, hello(e.clock.Now().Add(-300*time.Millisecond)))
	recv(t, s)
	send(t, s, batch(1, e.clock.Now().Add(-100*time.Millisecond), 1))
	recv(t, s)
	got := e.store.Series("alpha", "host.cpu.percent", e.clock.Now())
	if len(got) != 1 || !got[0].T.Equal(e.clock.Now().Add(-time.Second)) {
		t.Fatalf("stored %v", got)
	}
}

func TestResendPublishesOnce(t *testing.T) {
	e := setup(t)
	updates, cancel := e.hub.Subscribe()
	defer cancel()
	s := e.connect(t)
	for seq := uint64(1); seq <= 2; seq++ {
		send(t, s, batch(seq, e.clock.Now(), 42))
		recv(t, s)
	}
	if len(updates) != 1 {
		t.Fatalf("%d updates", len(updates))
	}
}

func only(token, name string) Lookup {
	return func(_ context.Context, got string) (string, bool, error) { return name, got == token, nil }
}

func TestRemoveDropsLiveStream(t *testing.T) {
	e := setup(t)
	s := e.connect(t)
	send(t, s, batch(1, e.clock.Now(), 1))
	recv(t, s)
	e.hub.Remove("alpha")
	if _, err := s.Recv(); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("err %v", err)
	}
	if a := e.hub.Agents(); len(a) != 0 {
		t.Fatalf("agents %+v", a)
	}
	if got := e.store.Series("alpha", "host.cpu.percent", e.clock.Now()); len(got) != 0 {
		t.Fatalf("series %v", got)
	}
}

func TestNothingIngestedAfterRemove(t *testing.T) {
	e := setup(t)
	s := e.connect(t)
	started := make(chan struct{})
	go func() {
		for i := 1; i <= 2000; i++ {
			if s.Send(batch(uint64(i), e.clock.Now().Add(-time.Duration(i%200)*time.Second), float64(i))) != nil {
				return
			}
			if i == 50 {
				close(started)
			}
		}
	}()
	go func() {
		for {
			if _, err := s.Recv(); err != nil {
				return
			}
		}
	}()
	<-started
	e.hub.Remove("alpha")
	time.Sleep(200 * time.Millisecond)
	if got := e.store.Series("alpha", "host.cpu.percent", e.clock.Now()); len(got) != 0 {
		t.Fatalf("%d points after remove", len(got))
	}
}

func TestRemoveDuringConnect(t *testing.T) {
	e := setup(t)
	calls := 0
	e.hub.lookup = func(context.Context, string) (string, bool, error) {
		calls++
		if calls == 1 {
			e.hub.Remove("alpha") // revoked between the key check and the stream registering
			return "alpha", true, nil
		}
		return "", false, nil
	}
	s := e.open(t, token)
	_ = s.Send(hello(e.clock.Now()))
	if m, err := s.Recv(); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("got %v, %v", m, err)
	}
	if a := e.hub.Agents(); len(a) != 0 {
		t.Fatalf("agents %+v", a)
	}
}

func TestLookupErrorIsUnavailable(t *testing.T) {
	e := setup(t)
	e.hub.lookup = func(context.Context, string) (string, bool, error) { return "", false, errors.New("disk") }
	s := e.open(t, token)
	_ = s.Send(hello(e.clock.Now()))
	if _, err := s.Recv(); status.Code(err) != codes.Unavailable {
		t.Fatalf("err %v", err)
	}
}

func TestAddShowsNeverSeenAgent(t *testing.T) {
	e := setup(t)
	e.hub.Add("beta")
	if a := e.hub.Agents(); len(a) != 2 || a[1].Name != "beta" || a[1].Online {
		t.Fatalf("agents %+v", a)
	}
}
