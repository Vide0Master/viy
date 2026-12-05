package db

import (
	"errors"
	"slices"
	"testing"
)

func named(t *testing.T, d *DB, name string) int64 {
	t.Helper()
	s := Service{Name: name, Rule: "all"}
	if err := d.SaveService(ctx, &s); err != nil {
		t.Fatal(err)
	}
	return s.ID
}

func TestIncidentGathersUpdates(t *testing.T) {
	d := temp(t)
	a, b := named(t, d, "a"), named(t, d, "b")
	i := Incident{Title: " Outage ", Services: []int64{a, a, b}}
	if err := d.CreateIncident(ctx, &i, Update{At: 100, Stage: "investigating", Text: "looking"}); err != nil {
		t.Fatal(err)
	}
	if err := d.AddUpdate(ctx, i.ID, Update{At: 200, Stage: "resolved"}); err != nil {
		t.Fatal(err)
	}
	if err := d.DeleteService(ctx, a); err != nil {
		t.Fatal(err)
	}
	all, err := d.Incidents(ctx)
	if err != nil || len(all) != 1 {
		t.Fatal(all, err)
	}
	got := all[0]
	if got.Title != "Outage" || !slices.Equal(got.Services, []int64{b}) || len(got.Updates) != 2 ||
		got.Updates[0].Stage != "resolved" || got.Updates[1].Text != "looking" {
		t.Fatalf("%+v", got)
	}
	got.Title, got.Services = "Renamed", nil
	if err := d.SaveIncident(ctx, &got); err != nil {
		t.Fatal(err)
	}
	if all, _ = d.Incidents(ctx); all[0].Title != "Renamed" || len(all[0].Services) != 0 || len(all[0].Updates) != 2 {
		t.Fatalf("%+v", all[0])
	}
	if err := d.DeleteIncident(ctx, got.ID); err != nil {
		t.Fatal(err)
	}
	if all, _ = d.Incidents(ctx); len(all) != 0 {
		t.Fatal(all)
	}
}

func TestIncidentRefusals(t *testing.T) {
	d := temp(t)
	refused := func(err error, field string) {
		t.Helper()
		var invalid Invalid
		if !errors.As(err, &invalid) || invalid.Field != field {
			t.Fatal(field, err)
		}
	}
	ok := Update{At: 1, Stage: "investigating"}
	refused(d.CreateIncident(ctx, &Incident{Title: " "}, ok), "title")
	refused(d.CreateIncident(ctx, &Incident{Title: "t"}, Update{At: 1, Stage: "fine"}), "stage")
	refused(d.CreateIncident(ctx, &Incident{Title: "t", Services: []int64{99}}, ok), "services")
	if all, _ := d.Incidents(ctx); len(all) != 0 {
		t.Fatal(all)
	}
	if err := d.AddUpdate(ctx, 99, ok); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if err := d.SaveIncident(ctx, &Incident{ID: 99, Title: "t"}); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	a := named(t, d, "a")
	refused(d.SaveMaintenance(ctx, &Maintenance{Description: " ", Start: 1, End: 2, Services: []int64{a}}), "description")
	refused(d.SaveMaintenance(ctx, &Maintenance{Description: "d", Start: 2, End: 2, Services: []int64{a}}), "end")
	refused(d.SaveMaintenance(ctx, &Maintenance{Description: "d", End: 2, Services: []int64{a}}), "start")
	refused(d.SaveMaintenance(ctx, &Maintenance{Description: "d", Start: 1, End: 2}), "services")
	if err := d.SaveMaintenance(ctx, &Maintenance{ID: 99, Description: "d", Start: 1, End: 2, Services: []int64{a}}); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}

func TestMaintenanceSaved(t *testing.T) {
	d := temp(t)
	a, b := named(t, d, "a"), named(t, d, "b")
	m := Maintenance{Description: "disks", Start: 500, End: 900, Services: []int64{a}}
	if err := d.SaveMaintenance(ctx, &m); err != nil {
		t.Fatal(err)
	}
	m.End, m.Services = 1000, []int64{b}
	if err := d.SaveMaintenance(ctx, &m); err != nil {
		t.Fatal(err)
	}
	all, err := d.Maintenances(ctx)
	if err != nil || len(all) != 1 || all[0].End != 1000 || !slices.Equal(all[0].Services, []int64{b}) {
		t.Fatal(all, err)
	}
	if err := d.DeleteMaintenance(ctx, m.ID); err != nil {
		t.Fatal(err)
	}
	if err := d.DeleteMaintenance(ctx, m.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}
