package hub

import (
	"context"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	viyv1 "github.com/Vide0Master/viy/gen/viy/v1"
)

func ended(t *testing.T, s stream) codes.Code {
	t.Helper()
	for {
		if _, err := s.Recv(); err != nil {
			return status.Code(err)
		}
	}
}

func TestOnlyKnownMetricsAreKept(t *testing.T) {
	e := setup(t)
	s := e.connect(t)
	at := e.clock.Now()
	send(t, s, &viyv1.AgentMessage{Msg: &viyv1.AgentMessage_Batch{Batch: &viyv1.MetricBatch{Seq: 1, Samples: []*viyv1.Sample{
		{Name: "made.up", UnixMs: at.UnixMilli(), Value: 1},
		{Name: "host.mem.percent", UnixMs: at.UnixMilli(), Value: 101},
		{Name: "host.disk.percent", UnixMs: at.UnixMilli(), Value: 40},
	}}}})
	recv(t, s) // the ack
	for name, want := range map[string]int{"made.up": 0, "host.mem.percent": 0, "host.disk.percent": 1} {
		if got := len(e.store.Series("alpha", name, at)); got != want {
			t.Error(name, got)
		}
	}
}

func TestAFloodingKeyIsPutAside(t *testing.T) {
	e := setup(t)
	e.hub.Burst = 20
	s := e.connect(t)
	for range 40 {
		if s.Send(heartbeat()) != nil {
			break
		}
	}
	if code := ended(t, s); code != codes.ResourceExhausted {
		t.Fatal(code)
	}
	if a := e.hub.Agents()[0]; !a.BlockedUntil.Equal(e.clock.Now().Add(blockFor)) {
		t.Fatalf("%+v", a)
	}
	if code := ended(t, e.open(t, token)); code != codes.ResourceExhausted {
		t.Fatal("taken back at once", code)
	}
	e.clock.Advance(blockFor + time.Second)
	e.connect(t)
	if a := e.hub.Agents()[0]; !a.BlockedUntil.IsZero() {
		t.Fatalf("%+v", a)
	}
}

func TestASteadyAgentWithABacklogPasses(t *testing.T) {
	e := setup(t)
	s := e.connect(t)
	for i := range 7300 { // all an agent's buffer can hold, and some
		send(t, s, batch(uint64(i+1), e.clock.Now(), 1))
		recv(t, s)
	}
}

func TestAKeyBoundToAnAddress(t *testing.T) {
	e := setup(t)
	bound := "10.1.2.3"
	e.hub.Address = func(context.Context, string) (string, error) { return bound, nil }
	if code := ended(t, e.open(t, token)); code != codes.PermissionDenied {
		t.Fatal(code)
	}
	if a := e.hub.Agents()[0]; a.Refused != "bufconn" || a.RefusedAt.IsZero() {
		t.Fatalf("%+v", a)
	}
	bound = "bufconn"
	s := e.connect(t)
	if a := e.hub.Agents()[0]; a.IP != "bufconn" || a.Refused != "" {
		t.Fatalf("%+v", a)
	}
	e.hub.Kick("alpha")
	ended(t, s)
	if len(e.hub.Agents()) != 1 {
		t.Fatal("kicking forgot the agent")
	}
}
