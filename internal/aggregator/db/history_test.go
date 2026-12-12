package db

import (
	"database/sql"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestHoursAddUp(t *testing.T) {
	d := temp(t)
	hour := func(b Bucket) map[string]Bucket { return map[string]Bucket{"check/1": b} }
	var first, second Bucket
	first.T, second.T = 3600, 3600
	first.Add(10, true)
	first.Add(0, false)
	second.Add(30, true)
	for _, b := range []Bucket{first, second} {
		if err := d.AddHours(ctx, hour(b)); err != nil {
			t.Fatal(err)
		}
	}
	got, err := d.Hours(ctx, "check/1", 0)
	want := Bucket{T: 3600, Min: 10, Max: 30, Sum: 40, N: 2, Fails: 1}
	if err != nil || len(got) != 1 || got[0] != want {
		t.Fatalf("%+v %v", got, err)
	}
}

// A bucket of failures only has no times; it must not drag the minimum to zero.
func TestFailuresKeepMinimum(t *testing.T) {
	var a, b Bucket
	a.Add(0, false)
	b.Add(50, true)
	a.Merge(b)
	if a.Min != 50 || a.Max != 50 || a.N != 1 || a.Fails != 1 {
		t.Fatalf("%+v", a)
	}
	d := temp(t)
	var only Bucket
	only.Add(0, false)
	for _, x := range []Bucket{only, b} {
		x.T = 7200
		if err := d.AddHours(ctx, map[string]Bucket{"s": x}); err != nil {
			t.Fatal(err)
		}
	}
	got, _ := d.Hours(ctx, "s", 0)
	if len(got) != 1 || got[0].Min != 50 {
		t.Fatalf("%+v", got)
	}
}

func TestPruneDropsOldAndOrphaned(t *testing.T) {
	d := temp(t)
	create(t, d, "alpha")
	s := Service{Name: "s", Rule: "all", Checks: []Check{{Type: "tcp", Target: "h:1", Agent: "alpha", Interval: 10, Timeout: 2}}}
	if err := d.SaveService(ctx, &s); err != nil {
		t.Fatal(err)
	}
	b := func(at int64) Bucket { x := Bucket{T: at}; x.Add(1, true); return x }
	kept := CheckSeries(s.Checks[0].ID)
	for series, at := range map[string]int64{kept: 100 * 3600, CheckSeries(999): 100 * 3600, "agent/alpha/cpu": 100 * 3600} {
		if err := d.AddHours(ctx, map[string]Bucket{series: b(at)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.AddHours(ctx, map[string]Bucket{kept: b(3600)}); err != nil {
		t.Fatal(err)
	}
	if err := d.Prune(ctx, 50*3600); err != nil {
		t.Fatal(err)
	}
	count := func(series string) int { got, _ := d.Hours(ctx, series, 0); return len(got) }
	if count(kept) != 1 || count(CheckSeries(999)) != 0 || count("agent/alpha/cpu") != 1 {
		t.Fatal(count(kept), count(CheckSeries(999)), count("agent/alpha/cpu"))
	}
	// A later agent of the same name must not inherit the graphs.
	if err := d.DeleteAgent(ctx, "alpha"); err != nil {
		t.Fatal(err)
	}
	if count("agent/alpha/cpu") != 0 {
		t.Fatal("agent history stayed")
	}
}

func TestEventsKeepTheStateBeforeTheWindow(t *testing.T) {
	d := temp(t)
	s := Service{Name: "s", Rule: "all"}
	if err := d.SaveService(ctx, &s); err != nil {
		t.Fatal(err)
	}
	for _, e := range []Event{{Service: s.ID, Status: 1, Effect: "ok", At: 10}, {Service: s.ID, Status: 2, Effect: "outage", At: 20}, {Service: s.ID, Status: 1, Effect: "ok", At: 30}} {
		if err := d.AddEvent(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	got, err := d.Events(ctx, 25)
	if err != nil || len(got[s.ID]) != 2 || got[s.ID][0].At != 20 || got[s.ID][1].At != 30 {
		t.Fatalf("%+v %v", got, err)
	}
	last, err := d.LastEvents(ctx)
	if err != nil || last[s.ID].At != 30 {
		t.Fatalf("%+v %v", last, err)
	}
	if err := d.AddEvent(ctx, Event{Service: 999, Status: 1, Effect: "ok", At: 40}); err != nil {
		t.Fatal("a service deleted meanwhile is simply not recorded", err)
	}
	if err := d.DeleteService(ctx, s.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := d.Events(ctx, 0); len(got) != 0 {
		t.Fatal(got)
	}
}

// A database written by the previous version has no view column.
func TestDatabaseWithoutViewColumnOpens(t *testing.T) {
	path := filepath.Join(t.TempDir(), "viy.db")
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = raw.Exec(`CREATE TABLE services (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, group_id INTEGER, rule TEXT NOT NULL, position INTEGER NOT NULL);
		INSERT INTO services (name, rule, position) VALUES ('old', 'all', 1)`)
	if err != nil {
		t.Fatal(err)
	}
	_ = raw.Close()
	d := open(t, path)
	got, err := d.Services(ctx)
	if err != nil || len(got) != 1 || got[0].Name != "old" || got[0].View != "history" {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestServiceView(t *testing.T) {
	d := temp(t)
	s := Service{Name: "s", Rule: "all"}
	if err := d.SaveService(ctx, &s); err != nil || s.View != "history" {
		t.Fatal(s.View, err)
	}
	s.View = "status"
	if err := d.SaveService(ctx, &s); err != nil {
		t.Fatal(err)
	}
	if got, _ := d.Services(ctx); got[0].View != "status" {
		t.Fatal(got[0].View)
	}
	s.View = "everything"
	if err := d.SaveService(ctx, &s); err == nil {
		t.Fatal("unknown view accepted")
	}
}

func TestHistorySettings(t *testing.T) {
	d := temp(t)
	got, err := d.History(ctx)
	if err != nil || got != (History{Days: 90, PageDays: 90}) {
		t.Fatalf("%+v %v", got, err)
	}
	if err := d.SaveHistory(ctx, History{Days: 400, PageDays: 30}); err != nil {
		t.Fatal(err)
	}
	if got, _ := d.History(ctx); got.Days != 400 || got.PageDays != 30 {
		t.Fatal(got)
	}
	for _, bad := range []History{{Days: 0, PageDays: 30}, {Days: 5000, PageDays: 30}, {Days: 90, PageDays: 45}} {
		if d.SaveHistory(ctx, bad) == nil {
			t.Fatal("accepted", bad)
		}
	}
}

// An installation from an earlier version gets the certificate status once; deleting it sticks.
func TestExpiringStatusIsAddedOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "viy.db")
	d := open(t, path)
	for _, q := range []string{`DELETE FROM statuses WHERE builtin = 'expiring'`, `DELETE FROM settings WHERE key = 'builtin.expiring'`} {
		if _, err := d.SQL.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	d.Close()
	d = open(t, path)
	names := func() (out []string) {
		all, err := d.Statuses(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range all {
			out = append(out, s.Builtin)
		}
		return out
	}
	if got := strings.Join(names(), " "); got != "down slow expiring up maintenance nodata" {
		t.Fatal(got)
	}
	all, _ := d.Statuses(ctx)
	if err := d.DeleteStatus(ctx, all[2].ID); err != nil {
		t.Fatal(err)
	}
	d.Close()
	d = open(t, path)
	if got := strings.Join(names(), " "); got != "down slow up maintenance nodata" {
		t.Fatal(got)
	}
}

func TestPruneForgetsOldRecords(t *testing.T) {
	d := temp(t)
	busy, silent, steady := named(t, d, "busy"), named(t, d, "silent"), named(t, d, "steady")
	for _, e := range []Event{{Service: busy, At: 100}, {Service: busy, At: 200}, {Service: busy, At: 5000}, {Service: steady, At: 50}} {
		if err := d.AddEvent(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	incident := func(title string, at int64, stage string) {
		t.Helper()
		if err := d.CreateIncident(ctx, &Incident{Title: title, Services: []Affected{{ID: busy}}}, Update{At: at, Stage: stage}); err != nil {
			t.Fatal(err)
		}
	}
	incident("long over", 100, "resolved")
	incident("still open", 100, "monitoring")
	incident("just over", 5000, "resolved")
	for _, end := range []int64{200, 9000} {
		if err := d.SaveMaintenance(ctx, &Maintenance{Title: "t", Description: "work", Start: 100, Deadlines: []Deadline{{At: end}}, Services: []Affected{{ID: silent}}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.Prune(ctx, 1000); err != nil {
		t.Fatal(err)
	}
	events, err := d.Events(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	// What was in force at the edge stays: without it a quiet service would lose its status.
	times := func(service int64) (out []int64) {
		for _, e := range events[service] {
			out = append(out, e.At)
		}
		return out
	}
	if !slices.Equal(times(busy), []int64{200, 5000}) || !slices.Equal(times(steady), []int64{50}) || len(times(silent)) != 0 {
		t.Fatal(events)
	}
	incidents, err := d.Incidents(ctx)
	if err != nil || len(incidents) != 2 || incidents[0].Title != "just over" || incidents[1].Title != "still open" {
		t.Fatal(incidents, err)
	}
	if windows, err := d.Maintenances(ctx); err != nil || len(windows) != 1 || windows[0].End != 9000 {
		t.Fatal(windows, err)
	}
}

// Visitors ask for this: it must not read every event there ever was.
func TestEventsAreFoundByIndex(t *testing.T) {
	d := temp(t)
	var plan []string
	err := each(ctx, d.SQL, func(r *sql.Rows) error {
		var id, parent, unused int
		var detail string
		err := r.Scan(&id, &parent, &unused, &detail)
		plan = append(plan, detail)
		return err
	}, `EXPLAIN QUERY PLAN SELECT service_id, status, effect, at FROM events WHERE `+eventsSince+` ORDER BY at, id`, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if text := strings.Join(plan, "\n"); strings.Contains(text, "SCAN events") || strings.Contains(text, "SCAN e\n") || !strings.Contains(text, "events_by_service") {
		t.Fatal(text)
	}
}

func TestServiceViewDays(t *testing.T) {
	d := temp(t)
	s := Service{Name: "s", Rule: "all", View: "days"}
	if err := d.SaveService(ctx, &s); err != nil {
		t.Fatal(err)
	}
	if got, _ := d.Services(ctx); got[0].View != "days" {
		t.Fatal(got[0].View)
	}
}
