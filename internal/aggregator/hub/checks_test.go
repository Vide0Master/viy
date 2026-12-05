package hub

import (
	"slices"
	"sync"
	"testing"
	"time"

	viyv1 "github.com/Vide0Master/viy/gen/viy/v1"
)

type fakeMonitor struct {
	mu      sync.Mutex
	list    []*viyv1.CheckSpec
	agents  []string
	results []*viyv1.CheckResult
	offset  time.Duration
}

func (f *fakeMonitor) Specs(string) []*viyv1.CheckSpec {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.list)
}

func (f *fakeMonitor) Report(agent string, r []*viyv1.CheckResult, offset time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.agents = append(f.agents, agent)
	f.results = append(f.results, r...)
	f.offset = offset
}

func (f *fakeMonitor) set(ids ...int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.list = nil
	for _, id := range ids {
		f.list = append(f.list, &viyv1.CheckSpec{Id: id})
	}
}

func (f *fakeMonitor) reported() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.results)
}

func withMonitor(t *testing.T, ids ...int64) (env, *fakeMonitor) {
	t.Helper()
	f := &fakeMonitor{}
	f.set(ids...)
	e := setup(t)
	e.hub.monitor = f
	return e, f
}

func list(t *testing.T, s stream) []int64 {
	t.Helper()
	m := recv(t, s).GetCheckList()
	if m == nil {
		t.Fatal("no check list")
	}
	out := []int64{}
	for _, c := range m.Checks {
		out = append(out, c.Id)
	}
	return out
}

func results(seq uint64, id int64) *viyv1.AgentMessage {
	return &viyv1.AgentMessage{Msg: &viyv1.AgentMessage_Batch{Batch: &viyv1.MetricBatch{
		Seq: seq, Results: []*viyv1.CheckResult{{Id: id}}}}}
}

func TestListSentAfterWelcome(t *testing.T) {
	e, _ := withMonitor(t, 1, 2)
	if got := list(t, e.connect(t)); !slices.Equal(got, []int64{1, 2}) {
		t.Fatal(got)
	}
}

func TestRefreshSendsNewList(t *testing.T) {
	e, f := withMonitor(t, 1)
	a, b := e.connect(t), e.connect(t)
	list(t, a)
	list(t, b)
	f.set()
	e.hub.Refresh()
	if len(list(t, a)) != 0 || len(list(t, b)) != 0 {
		t.Fatal("old list")
	}
}

func TestResultsReported(t *testing.T) {
	e, f := withMonitor(t)
	s := e.open(t, token)
	send(t, s, hello(e.clock.Now().Add(-time.Hour)))
	recv(t, s)
	list(t, s)
	send(t, s, results(4, 9))
	if seq := recv(t, s).GetAck().GetSeq(); seq != 4 {
		t.Fatal(seq)
	}
	if f.reported() != 1 || f.agents[0] != "alpha" || f.results[0].Id != 9 || f.offset != time.Hour {
		t.Fatal(f.agents, f.results, f.offset)
	}
}

func TestNothingReportedAfterRemove(t *testing.T) {
	e, f := withMonitor(t)
	s := e.connect(t)
	list(t, s)
	send(t, s, results(1, 1))
	recv(t, s)
	e.hub.Remove("alpha")
	_ = s.Send(results(2, 1))
	time.Sleep(100 * time.Millisecond)
	if f.reported() != 1 {
		t.Fatal(f.reported())
	}
}

func TestCapable(t *testing.T) {
	e, _ := withMonitor(t)
	e.connect(t) // announces only "host"
	if len(e.hub.Capable()) != 0 {
		t.Fatal(e.hub.Capable())
	}
	s := e.open(t, token)
	m := hello(e.clock.Now())
	m.GetHello().Modules = []string{"checks"}
	send(t, s, m)
	recv(t, s)
	if !e.hub.Capable()["alpha"] {
		t.Fatal("not capable")
	}
	e.clock.Advance(OfflineAfter)
	if len(e.hub.Capable()) != 0 {
		t.Fatal("offline agent capable")
	}
}
