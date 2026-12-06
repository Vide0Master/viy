package db

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/Vide0Master/viy/internal/status"
)

func files(t *testing.T, dir string) (out []string) {
	t.Helper()
	list, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range list {
		out = append(out, f.Name())
	}
	return out
}

func TestDailyCopies(t *testing.T) {
	d := temp(t)
	named(t, d, "kept")
	dir := filepath.Join(t.TempDir(), "backups")
	day := time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "mine.db"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for i := range 9 {
		for range 2 {
			if err := d.Daily(ctx, dir, day.AddDate(0, 0, i)); err != nil {
				t.Fatal(err)
			}
		}
	}
	want := []string{"mine.db"}
	for i := 3; i <= 9; i++ {
		want = append(want, "viy-2026-12-0"+string(rune('0'+i))+".db")
	}
	if got := files(t, dir); !slices.Equal(got, want) {
		t.Fatal(got)
	}
	copied := open(t, filepath.Join(dir, "viy-2026-12-09.db"))
	if services, err := copied.Services(ctx); err != nil || len(services) != 1 || services[0].Name != "kept" {
		t.Fatal(services, err)
	}
}

// configured has a group, an own status and a service whose check refers to it.
func configured(t *testing.T) (*DB, Exported) {
	t.Helper()
	d := temp(t)
	create(t, d, "alpha")
	group := Group{Name: "g"}
	own := status.Status{Name: "Gone", Icon: "fire", Color: "#ff0000", Effect: status.Outage, Condition: status.Condition{Kind: status.Failure, Count: 5}}
	if err := errors.Join(d.SaveGroup(ctx, &group), d.SaveStatus(ctx, &own)); err != nil {
		t.Fatal(err)
	}
	s := Service{Name: "site", Group: group.ID, Rule: "any", Checks: []Check{{Type: "tcp", Target: "h:1", Agent: "alpha", Interval: 10, Timeout: 2,
		Overrides: map[int64]status.Override{own.ID: {Count: 7}}}}}
	if err := d.SaveService(ctx, &s); err != nil {
		t.Fatal(err)
	}
	if err := d.AddEvent(ctx, Event{Service: s.ID, Status: own.ID, Effect: "outage", At: 100}); err != nil {
		t.Fatal(err)
	}
	e, err := d.Export(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return d, e
}

func TestRestoreBringsBackAndKeepsHistory(t *testing.T) {
	d, want := configured(t)
	named(t, d, "added later")
	changed := want.Services[0]
	changed.Rule, changed.Checks = "all", slices.Clone(changed.Checks)
	changed.Checks[0].Target = "other:2"
	extra := status.Status{Name: "Extra", Icon: "info", Color: "#000000", Effect: status.OK, Condition: status.Condition{Kind: status.Success, Count: 1}}
	if err := errors.Join(d.SaveService(ctx, &changed), d.SaveStatus(ctx, &extra), d.DeleteGroup(ctx, want.Groups[0].ID)); err != nil {
		t.Fatal(err)
	}
	missing, err := d.Restore(ctx, want)
	if err != nil || len(missing) != 0 {
		t.Fatal(missing, err)
	}
	got, err := d.Export(ctx)
	if err != nil {
		t.Fatal(err)
	}
	s, w := got.Services[0], want.Services[0]
	if len(got.Services) != 1 || s.ID != w.ID || s.Rule != "any" || s.Group != got.Groups[0].ID || got.Groups[0].Name != "g" ||
		s.Checks[0].ID != w.Checks[0].ID || s.Checks[0].Target != "h:1" || !reflect.DeepEqual(s.Checks[0].Overrides, w.Checks[0].Overrides) ||
		!reflect.DeepEqual(got.Statuses, want.Statuses) {
		t.Fatalf("%+v\n%+v", got, want)
	}
	if events, _ := d.Events(ctx, 0); len(events[w.ID]) != 1 {
		t.Fatal("history lost", events)
	}
}

func TestRestoreIntoAnotherInstance(t *testing.T) {
	_, file := configured(t)
	d := temp(t)
	// The other instance used the same numbers for other things.
	other := status.Status{Name: "Other", Icon: "info", Color: "#000000", Effect: status.OK, Condition: status.Condition{Kind: status.Success, Count: 1}}
	if err := d.SaveStatus(ctx, &other); err != nil {
		t.Fatal(err)
	}
	stranger := named(t, d, "stranger")
	if err := d.AddEvent(ctx, Event{Service: stranger, Status: 1, Effect: "outage", At: 5}); err != nil {
		t.Fatal(err)
	}
	missing, err := d.Restore(ctx, file)
	if err != nil || !slices.Equal(missing, []string{"alpha"}) {
		t.Fatal(missing, err)
	}
	got, _ := d.Export(ctx)
	check := got.Services[0].Checks[0]
	var gone int64
	for _, s := range got.Statuses {
		if s.Name == "Gone" {
			gone = s.ID
		}
		if s.Name == "Other" {
			t.Fatal("a status absent from the file stayed")
		}
	}
	if check.Agent != "" || len(got.Services) != 1 || got.Services[0].Name != "site" || check.Overrides[gone].Count != 7 {
		t.Fatalf("%+v", got)
	}
	if events, _ := d.Events(ctx, 0); len(events) != 0 {
		t.Fatal("another service's history was taken over", events)
	}
}

func TestRefusedRestoreChangesNothing(t *testing.T) {
	d, file := configured(t)
	before, _ := d.Export(ctx)
	bad := file
	bad.Groups = nil
	bad.Services = []Service{file.Services[0]}
	bad.Services[0].Group = 0
	bad.Services[0].Checks = []Check{{Type: "tcp", Target: "nonsense", Interval: 10, Timeout: 2}}
	_, err := d.Restore(ctx, bad)
	var invalid Invalid
	if !errors.As(err, &invalid) || invalid.Field != "services.0.checks.0.target" {
		t.Fatal(err)
	}
	for _, broken := range []Exported{{}, {Viy: 1}} {
		if _, err := d.Restore(ctx, broken); !errors.As(err, &invalid) {
			t.Fatal(err)
		}
	}
	if after, _ := d.Export(ctx); !reflect.DeepEqual(before, after) {
		t.Fatalf("%+v\n%+v", before, after)
	}
}

func TestDailyDropsAgedCopies(t *testing.T) {
	d := temp(t)
	dir := t.TempDir()
	now := time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC)
	if err := d.SaveHistory(ctx, History{Days: 30, PageDays: 30}); err != nil {
		t.Fatal(err)
	}
	for name, age := range map[string]int{"before-restore-old.db": 31, "before-restore-new.db": 29, "viy-2026-01-01.db.part": 2, "mine.db": 400} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		at := now.AddDate(0, 0, -age)
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.Daily(ctx, dir, now); err != nil {
		t.Fatal(err)
	}
	if got := files(t, dir); !slices.Equal(got, []string{"before-restore-new.db", "mine.db", "viy-2026-12-01.db"}) {
		t.Fatal(got)
	}
}
