package monitor

import (
	"testing"
	"time"

	viyv1 "github.com/Vide0Master/viy/gen/viy/v1"
	"github.com/Vide0Master/viy/internal/aggregator/db"
	"github.com/Vide0Master/viy/internal/status"
)

func hiding(id int64) []status.Status {
	d := defs()
	d[id-1].Internal = true
	return d
}

func (e *env) both(t *testing.T, public, full int64) {
	t.Helper()
	s := e.m.Snapshot(map[string]bool{"alpha": true}).Services[0]
	if s.Status != public || s.Full != full {
		t.Fatalf("status %d full %d, want %d %d", s.Status, s.Full, public, full)
	}
}

// expiringRun reports a passing result whose certificate runs out tomorrow.
func (e *env) expiringRun() {
	e.now = e.now.Add(10 * time.Second)
	r := e.result(true, 5)
	r.CertExpiresUnix = e.now.Add(24 * time.Hour).Unix()
	e.m.Report("alpha", []*viyv1.CheckResult{r}, 0)
}

func TestInternalStatusStaysWithTheAdmin(t *testing.T) {
	e := setup()
	e.load(hiding(expiring), check(1, "alpha"))
	e.expiringRun()
	e.both(t, up, expiring)
	if s := e.m.Snapshot(map[string]bool{"alpha": true}); s.Banner != "ok" || s.Services[0].Cause != "" || s.Services[0].Checks[0].Status != expiring {
		t.Fatalf("%q %+v", s.Banner, s.Services[0])
	}
}

// Marking a status that holds already needs no new result.
func TestMarkingActsAtOnce(t *testing.T) {
	e := setup()
	e.expiringRun()
	e.both(t, expiring, expiring)
	e.load(hiding(expiring), check(1, "alpha"))
	e.both(t, up, expiring)
}

func TestInternalCheck(t *testing.T) {
	hidden := check(2, "alpha")
	hidden.Internal = true
	e := setup(check(1, "alpha"), hidden)
	report := func(first, second bool) {
		for range 3 {
			e.now = e.now.Add(10 * time.Second)
			a, b := e.result(first, 5), e.result(second, 5)
			b.Id = 2
			e.m.Report("alpha", []*viyv1.CheckResult{a, b}, 0)
		}
	}
	report(true, false)
	e.both(t, up, down)
	e.m.Load(defs(), nil, []db.Service{{ID: 10, Name: "s", Rule: "any", Checks: []db.Check{check(1, "alpha"), hidden}}})
	report(false, true)
	// What visitors see wrong is never missing from the full status.
	e.both(t, down, down)
}

func TestHandSetStatusIsBoth(t *testing.T) {
	e := setup()
	e.m.Load(hiding(expiring), nil, []db.Service{{ID: 10, Name: "s", Rule: "all", Manual: down, Checks: []db.Check{check(1, "alpha")}}})
	e.expiringRun()
	e.both(t, down, down)
}

// Telegram waits for an internal check to collect before calling it silent.
func TestCollectingInternalCheckGetsItsTime(t *testing.T) {
	hidden := check(2, "alpha")
	hidden.Internal, hidden.Interval = true, 60
	e := setup(check(1, "alpha"), hidden)
	e.run(5, true)
	s := e.m.Snapshot(map[string]bool{"alpha": true}).Services[0]
	if s.Status != up || s.Full != 0 || s.FullGrace < 4*time.Minute {
		t.Fatalf("status %d full %d grace %s", s.Status, s.Full, s.FullGrace)
	}
}

// A silent internal check hides nothing visitors see.
func TestSilentInternalCheckHidesNoPublicTrouble(t *testing.T) {
	hidden := check(2, "alpha")
	hidden.Internal = true
	e := setup(check(1, "alpha"), hidden)
	e.run(900, true, true, true)
	e.both(t, slow, slow)
}

// Nor does a passing internal check stand in for a public one that fell silent.
func TestPassingInternalCheckIsNoAnswerForThePublicOne(t *testing.T) {
	hidden := check(2, "beta")
	hidden.Internal = true
	e := setup()
	e.m.Load(defs(), nil, []db.Service{{ID: 10, Name: "s", Rule: "any", Checks: []db.Check{check(1, "alpha"), hidden}}})
	r := e.result(true, 5)
	r.Id = 2
	e.m.Report("beta", []*viyv1.CheckResult{r}, 0)
	s := e.m.Snapshot(map[string]bool{"beta": true}).Services[0]
	if s.Status != 0 || s.Full != 0 {
		t.Fatalf("status %d full %d", s.Status, s.Full)
	}
}
