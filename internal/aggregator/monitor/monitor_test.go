package monitor

import (
	"testing"
	"time"

	viyv1 "github.com/Vide0Master/viy/gen/viy/v1"
	"github.com/Vide0Master/viy/internal/aggregator/db"
	"github.com/Vide0Master/viy/internal/status"
)

const down, slow, expiring, up = 1, 2, 3, 4

func defs() []status.Status {
	d := status.Builtins()
	for i := range d {
		d[i].ID = int64(i + 1)
	}
	return d
}

func check(id int64, agent string) db.Check {
	return db.Check{ID: id, Revision: 1, Type: "tcp", Target: "h:1", Agent: agent, Interval: 10, Timeout: 2}
}

type env struct {
	m   *Monitor
	now time.Time
}

func setup(checks ...db.Check) *env {
	e := &env{now: time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)}
	e.m = New(func() time.Time { return e.now })
	if checks == nil {
		checks = []db.Check{check(1, "alpha")}
	}
	e.load(defs(), checks...)
	return e
}

func (e *env) load(d []status.Status, checks ...db.Check) {
	e.m.Load(d, nil, []db.Service{{ID: 10, Name: "s", Rule: "all", Checks: checks}})
}

func (e *env) result(ok bool, ms uint32) *viyv1.CheckResult {
	return &viyv1.CheckResult{Id: 1, Revision: 1, UnixMs: e.now.UnixMilli(), Ok: ok, LatencyMs: ms}
}

// run reports one result per interval.
func (e *env) run(ms uint32, oks ...bool) {
	for _, ok := range oks {
		e.now = e.now.Add(10 * time.Second)
		e.m.Report("alpha", []*viyv1.CheckResult{e.result(ok, ms)}, 0)
	}
}

func (e *env) state() int64 {
	return e.m.Snapshot(map[string]bool{"alpha": true}).Services[0].Checks[0].Status
}

func (e *env) expect(t *testing.T, want int64) {
	t.Helper()
	if got := e.state(); got != want {
		t.Fatalf("state %d, want %d", got, want)
	}
}

func TestReportedResultSetsState(t *testing.T) {
	e := setup()
	e.expect(t, 0)
	e.run(5, true)
	s := e.m.Snapshot(map[string]bool{"alpha": true})
	c := s.Services[0].Checks[0]
	if s.Banner != "ok" || s.Services[0].Status != up || s.Services[0].ID != 10 || c.Last == nil || !c.Last.OK || c.Last.Latency != 5*time.Millisecond {
		t.Fatalf("%+v %+v", s, c.Last)
	}
	e.run(5, false, false, false)
	e.expect(t, down)
}

func TestForeignAgentIgnored(t *testing.T) {
	e := setup()
	e.m.Report("beta", []*viyv1.CheckResult{e.result(true, 1)}, 0)
	e.expect(t, 0)
	e = setup(check(1, ""))
	e.m.Report("", []*viyv1.CheckResult{e.result(true, 1)}, 0)
	if c := e.m.Snapshot(map[string]bool{"": true}).Services[0].Checks[0]; c.Status != 0 || c.Last != nil {
		t.Fatalf("%+v", c)
	}
}

func TestOldRevisionIgnored(t *testing.T) {
	e := setup()
	e.run(5, true)
	changed := check(1, "alpha")
	changed.Revision = 2
	e.load(defs(), changed)
	e.expect(t, 0)
	e.run(5, true) // still revision 1
	e.expect(t, 0)
}

func TestUnchangedCheckKeepsResults(t *testing.T) {
	e := setup()
	e.run(5, true)
	e.load(defs(), check(1, "alpha"), check(2, "alpha"))
	e.expect(t, up)
}

func TestOutOfOrderIgnored(t *testing.T) {
	e := setup()
	e.run(5, true)
	late := e.result(false, 1)
	late.UnixMs -= 5000
	e.m.Report("alpha", []*viyv1.CheckResult{late, late, late}, 0)
	if c := e.m.Snapshot(nil).Services[0].Checks[0]; !c.Last.OK {
		t.Fatal("old result replaced a newer one")
	}
}

// After a reconnect the clock offset can differ by a second; the resent result
// must not be counted twice.
func TestResentWithOtherOffsetIgnored(t *testing.T) {
	e := setup()
	e.run(5, true, false)
	r := e.result(false, 5)
	e.now = e.now.Add(time.Second)
	e.m.Report("alpha", []*viyv1.CheckResult{r}, time.Second)
	e.run(5, false)
	e.expect(t, up) // two failures, not three
}

func TestFutureResultClamped(t *testing.T) {
	e := setup()
	e.m.Report("alpha", []*viyv1.CheckResult{e.result(true, 1)}, time.Hour)
	if c := e.m.Snapshot(nil).Services[0].Checks[0]; c.Last.At.After(e.now) {
		t.Fatal(c.Last.At)
	}
}

func TestStaleIsNoData(t *testing.T) {
	e := setup()
	e.run(5, true)
	e.now = e.now.Add(22 * time.Second) // two intervals and a timeout
	e.expect(t, up)
	e.now = e.now.Add(time.Second)
	e.expect(t, 0)
}

func TestIncapableAgentIsNoData(t *testing.T) {
	e := setup()
	e.run(5, true)
	s := e.m.Snapshot(map[string]bool{})
	if s.Services[0].Status != 0 || s.Banner != "nodata" || s.Services[0].Checks[0].Last == nil {
		t.Fatalf("%+v", s)
	}
}

func TestGapResetsHistory(t *testing.T) {
	e := setup()
	e.run(5, true, false, false)
	e.now = e.now.Add(time.Hour)
	e.run(5, false)
	e.expect(t, 0)
}

func TestHistoryIsBounded(t *testing.T) {
	e := setup()
	e.run(5, make([]bool, 30)...)
	if n := len(e.m.runs[1].history); n != status.MaxCount {
		t.Fatal(n)
	}
}

func TestEditedStatusReplays(t *testing.T) {
	e := setup()
	e.run(500, true, true, true)
	e.expect(t, up)
	d := defs()
	d[1].Condition.Millis = 100
	e.load(d, check(1, "alpha"))
	e.expect(t, slow)
}

func TestDeletedStatus(t *testing.T) {
	c := check(1, "alpha")
	c.Overrides = map[int64]status.Override{slow: {Millis: 1, Count: 1}}
	e := setup(c)
	e.run(5, true)
	e.expect(t, slow)
	d := defs()
	e.load(append(d[:1:1], d[2:]...), c) // the override stays behind
	e.expect(t, up)
}

func TestSpecs(t *testing.T) {
	web := db.Check{ID: 2, Revision: 4, Type: "http", Target: "http://x", Agent: "alpha", Interval: 30, Timeout: 5, ExpectCode: 204, SkipVerify: true}
	e := setup(web, check(3, "beta"), check(4, ""))
	specs := e.m.Specs("alpha")
	if len(specs) != 1 {
		t.Fatal(specs)
	}
	if s := specs[0]; s.Id != 2 || s.Revision != 4 || s.Type != "http" || s.Target != "http://x" || s.IntervalS != 30 || s.TimeoutS != 5 || s.ExpectCode != 204 || !s.SkipVerify {
		t.Fatal(s)
	}
	if len(e.m.Specs("")) != 0 {
		t.Fatal("unassigned checks handed out")
	}
}

func TestSettledNeedsEnoughResults(t *testing.T) {
	e := setup()
	one := func() ServiceState { return e.m.Snapshot(map[string]bool{"alpha": true}).Services[0] }
	e.run(10, true, true)
	if s := one(); s.Status != up || s.Settled {
		t.Fatalf("%+v", s)
	}
	e.run(10, true)
	if !one().Settled {
		t.Fatal("three results are enough")
	}
}

func TestSettledIgnoresUnwatchedChecks(t *testing.T) {
	e := setup()
	e.m.Load(defs(), nil, []db.Service{{ID: 10, Name: "s", Rule: "any", Checks: []db.Check{check(1, "alpha"), check(2, "alpha")}}})
	e.run(10, true, true, true)
	s := e.m.Snapshot(map[string]bool{"alpha": true}).Services[0]
	if s.Status != up || !s.Settled {
		t.Fatalf("%+v", s)
	}
}

func TestNoDataGrace(t *testing.T) {
	e := setup()
	grace := func(capable map[string]bool) time.Duration { return e.m.Snapshot(capable).Services[0].NoDataGrace }
	if g := grace(nil); g != time.Minute {
		t.Fatal(g)
	}
	if g := grace(map[string]bool{"alpha": true}); g != 92*time.Second { // 3×10 s + 2 s + 1 min
		t.Fatal(g)
	}
}

// A lost agent is not hidden behind another check that is still collecting.
func TestNoDataGraceIsTheShortest(t *testing.T) {
	e := setup(check(1, "alpha"), check(2, "beta"))
	g := e.m.Snapshot(map[string]bool{"alpha": true}).Services[0].NoDataGrace
	if g != time.Minute {
		t.Fatal(g)
	}
}

// With "any", one check still collecting can yet say the service works, however dead the others are.
func TestNoDataGraceWaitsForTheCollectingCheck(t *testing.T) {
	e := setup()
	e.m.Load(defs(), nil, []db.Service{{ID: 10, Name: "s", Rule: "any", Checks: []db.Check{check(1, "alpha"), check(2, "")}}})
	g := e.m.Snapshot(map[string]bool{"alpha": true}).Services[0].NoDataGrace
	if g != 92*time.Second {
		t.Fatal(g)
	}
}

func TestCertificateAndContainerAreKept(t *testing.T) {
	e := setup()
	res := e.result(true, 5)
	res.CertExpiresUnix = e.now.AddDate(0, 0, 3).Unix()
	res.Container = &viyv1.Container{State: "running", Restarts: 2, CpuPercent: 1.5, MemoryBytes: 1024}
	e.m.Report("alpha", []*viyv1.CheckResult{res}, 0)
	c := e.m.Snapshot(map[string]bool{"alpha": true}).Services[0].Checks[0]
	if c.Status != expiring || c.Last.CertExpires.Unix() != res.CertExpiresUnix {
		t.Fatalf("%d %+v", c.Status, c.Last)
	}
	if got := c.Last.Container; got == nil || got.State != "running" || got.Restarts != 2 || got.CPU != 1.5 || got.Memory != 1024 {
		t.Fatalf("%+v", got)
	}
	spec := db.Check{ID: 1, Revision: 2, Type: "dns", Target: "example.com", Agent: "alpha", Interval: 10, Timeout: 2,
		Record: "MX", Expect: "mx.example.com", Resolver: "1.1.1.1"}
	e.load(defs(), spec)
	if s := e.m.Specs("alpha")[0]; s.Record != "MX" || s.Expect != "mx.example.com" || s.Resolver != "1.1.1.1" {
		t.Fatal(s)
	}
}
