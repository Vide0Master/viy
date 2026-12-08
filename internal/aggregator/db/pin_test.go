package db

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"
)

func TestDeadlinesFinishingAndHandSetStatus(t *testing.T) {
	ctx := context.Background()
	d, err := Open(filepath.Join(t.TempDir(), "viy.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	s := Service{Name: "s", Rule: "all"}
	if err := d.SaveService(ctx, &s); err != nil {
		t.Fatal(err)
	}
	statuses, err := d.Statuses(ctx)
	if err != nil {
		t.Fatal(err)
	}
	id := map[string]int64{}
	for _, x := range statuses {
		id[x.Builtin] = x.ID
	}
	var invalid Invalid
	for _, refused := range []int64{id["nodata"], id["maintenance"], 999} {
		if err := d.SetManual(ctx, s.ID, refused, false); !errors.As(err, &invalid) {
			t.Fatal(refused, err)
		}
	}
	if err := d.SetManual(ctx, s.ID, id["down"], true); err != nil {
		t.Fatal(err)
	}
	if list, _ := d.Services(ctx); list[0].Manual != id["down"] || !list[0].ManualUntilData {
		t.Fatal(list)
	}

	m := Maintenance{Title: "t", Description: "d", Start: 100, Services: []Affected{{ID: s.ID, Status: id["slow"]}}}
	m.Deadlines = []Deadline{{At: 300}, {At: 200}}
	if err := d.SaveMaintenance(ctx, &m); !errors.As(err, &invalid) || invalid.Field != "deadlines" {
		t.Fatal(err)
	}
	m.Deadlines = nil // goes on until finished
	if err := d.SaveMaintenance(ctx, &m); err != nil || m.End != 0 {
		t.Fatal(m.End, err)
	}
	if err := d.Prune(ctx, 1_000_000); err != nil {
		t.Fatal(err)
	}
	if err := d.FinishMaintenance(ctx, m.ID, 500); err != nil {
		t.Fatal("an open window was pruned or not finished", err)
	}
	m.Deadlines = []Deadline{{At: 900, Message: "late"}}
	if err := d.SaveMaintenance(ctx, &m); err != nil {
		t.Fatal(err)
	}
	all, err := d.Maintenances(ctx)
	if err != nil || !all[0].Finished || all[0].End != 500 || !slices.Equal(all[0].Services, m.Services) {
		t.Fatalf("%+v %v", all, err)
	}
	// A deleted status lets go of what it held.
	if err := d.DeleteStatus(ctx, id["slow"]); err != nil {
		t.Fatal(err)
	}
	if all, _ = d.Maintenances(ctx); all[0].Services[0].Status != 0 {
		t.Fatal(all)
	}
}
