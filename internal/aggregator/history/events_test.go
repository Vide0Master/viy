package history

import (
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/Vide0Master/viy/internal/aggregator/db"
	"github.com/Vide0Master/viy/internal/aggregator/monitor"
	"github.com/Vide0Master/viy/internal/status"
)

var defs = []status.Status{{ID: 1, Effect: status.Outage}, {ID: 3, Effect: status.OK}}

func (e *env) service(t *testing.T) int64 {
	t.Helper()
	s := db.Service{Name: "s", Rule: "all"}
	if err := e.d.SaveService(ctx, &s); err != nil {
		t.Fatal(err)
	}
	return s.ID
}

func shows(id, st int64) monitor.Snapshot {
	return monitor.Snapshot{Defs: defs, Services: []monitor.ServiceState{{ID: id, Status: st, NoDataGrace: time.Minute}}}
}

func (e *env) tracker(t *testing.T) *Tracker {
	t.Helper()
	tr, err := NewTracker(ctx, e.d, func() time.Time { return e.now })
	if err != nil {
		t.Fatal(err)
	}
	return tr
}

// step moves the clock and shows the tracker one state.
func (e *env) step(t *testing.T, tr *Tracker, wait time.Duration, id, st int64) {
	t.Helper()
	e.now = e.now.Add(wait)
	if err := tr.Step(ctx, shows(id, st)); err != nil {
		t.Fatal(err)
	}
}

func (e *env) events(t *testing.T, id int64) (out []int64) {
	t.Helper()
	all, err := e.d.Events(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, ev := range all[id] {
		out = append(out, ev.Status)
	}
	return out
}

func equal(t *testing.T, got []int64, want ...int64) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatal(got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatal(got, want)
		}
	}
}

func TestChangesAreEvents(t *testing.T) {
	e := setup(t)
	id := e.service(t)
	tr := e.tracker(t)
	e.step(t, tr, 0, id, 0) // nothing known yet: nothing happened
	for _, st := range []int64{3, 3, 1, 1, 3} {
		e.step(t, tr, time.Second, id, st)
	}
	equal(t, e.events(t, id), 3, 1, 3)
}

func TestNoDataWaitsAndIsDatedFromItsStart(t *testing.T) {
	e := setup(t)
	id := e.service(t)
	tr := e.tracker(t)
	e.step(t, tr, 0, id, 3)
	e.step(t, tr, time.Second, id, 0)
	began := e.now
	e.step(t, tr, 30*time.Second, id, 0)
	e.step(t, tr, time.Second, id, 3) // back within the grace: never happened
	equal(t, e.events(t, id), 3)
	e.step(t, tr, time.Second, id, 0)
	began = e.now
	e.step(t, tr, 61*time.Second, id, 0)
	equal(t, e.events(t, id), 3, 0)
	last, _ := e.d.LastEvents(ctx)
	if last[id].At != began.Unix() {
		t.Fatal(last[id].At, began.Unix())
	}
}

func TestRestart(t *testing.T) {
	e := setup(t)
	id := e.service(t)
	e.step(t, e.tracker(t), 0, id, 3)
	// A quick restart changes nothing.
	if err := e.d.SetAlive(ctx, e.now.Unix()); err != nil {
		t.Fatal(err)
	}
	e.now = e.now.Add(40 * time.Second)
	tr := e.tracker(t)
	e.step(t, tr, 0, id, 0)
	e.step(t, tr, 10*time.Second, id, 3)
	equal(t, e.events(t, id), 3)
	// Hours without the aggregator are not hours of uptime.
	stopped := e.now.Unix()
	if err := e.d.SetAlive(ctx, stopped); err != nil {
		t.Fatal(err)
	}
	e.now = e.now.Add(5 * time.Hour)
	e.step(t, e.tracker(t), 0, id, 3)
	equal(t, e.events(t, id), 3, 0, 3)
	all, _ := e.d.Events(ctx, 0)
	if all[id][1].At != stopped {
		t.Fatal(all[id][1].At, stopped)
	}
}

func TestDays(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	at := func(day, hour int) int64 { return time.Date(2026, 12, day, hour, 0, 0, 0, time.UTC).Unix() }
	events := []db.Event{
		{Status: 3, Effect: "ok", At: at(4, 23)},
		{Status: 1, Effect: "outage", At: at(5, 6)},
		{Status: 2, Effect: "degraded", At: at(5, 12)},
		{Status: 0, Effect: "", At: at(5, 18)},
		{Status: 3, Effect: "ok", At: at(6, 6)},
	}
	days, uptime := Days(events, 3, now)
	want := []Day{
		{Date: "2026-12-04", Up: 3600},
		{Date: "2026-12-05", Up: 6 * 3600, Down: 6 * 3600, Degraded: 6 * 3600},
		{Date: "2026-12-06", Up: 6 * 3600},
	}
	for i := range want {
		if !reflect.DeepEqual(totals(days[i]), want[i]) {
			t.Fatalf("%+v", days)
		}
	}
	if uptime == nil || math.Abs(*uptime-100*19.0/25) > 0.001 {
		t.Fatal(uptime)
	}
	// An old event still in force covers the window; nothing known is no uptime at all.
	days, uptime = Days([]db.Event{{Status: 3, Effect: "ok", At: at(1, 0)}}, 2, now)
	if days[0].Up != 86400 || *uptime != 100 {
		t.Fatal(days, *uptime)
	}
	if _, uptime := Days(nil, 2, now); uptime != nil {
		t.Fatal(*uptime)
	}
}

// totals is a day without its parts.
func totals(d Day) Day { d.Parts = nil; return d }
