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
	i := Incident{Title: " Outage ", Services: []Affected{{ID: a}, {ID: a}, {ID: b}}}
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
	if got.Title != "Outage" || !slices.Equal(got.Services, []Affected{{ID: b}}) || len(got.Updates) != 2 ||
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
	refused(d.CreateIncident(ctx, &Incident{Title: "t", Services: []Affected{{ID: 99}}}, ok), "services")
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
	refused(d.SaveMaintenance(ctx, &Maintenance{Title: "t", Description: " ", Start: 1, Deadlines: []Deadline{{At: 2}}, Services: []Affected{{ID: a}}}), "description")
	refused(d.SaveMaintenance(ctx, &Maintenance{Title: "t", Description: "d", Start: 2, Deadlines: []Deadline{{At: 2}}, Services: []Affected{{ID: a}}}), "deadlines")
	refused(d.SaveMaintenance(ctx, &Maintenance{Title: "t", Description: "d", Deadlines: []Deadline{{At: 2}}, Services: []Affected{{ID: a}}}), "start")
	refused(d.SaveMaintenance(ctx, &Maintenance{Title: "t", Description: "d", Start: 1}), "services")
	if err := d.SaveMaintenance(ctx, &Maintenance{ID: 99, Title: "t", Description: "d", Start: 1, Deadlines: []Deadline{{At: 2}}, Services: []Affected{{ID: a}}}); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}

func TestMaintenanceSaved(t *testing.T) {
	d := temp(t)
	a, b := named(t, d, "a"), named(t, d, "b")
	m := Maintenance{Title: "t", Description: "disks", Start: 500, Deadlines: []Deadline{{At: 900}}, Services: []Affected{{ID: a}}}
	if err := d.SaveMaintenance(ctx, &m); err != nil {
		t.Fatal(err)
	}
	m.Deadlines, m.Services = []Deadline{{At: 1000}}, []Affected{{ID: b}}
	if err := d.SaveMaintenance(ctx, &m); err != nil {
		t.Fatal(err)
	}
	all, err := d.Maintenances(ctx)
	if err != nil || len(all) != 1 || all[0].End != 1000 || !slices.Equal(all[0].Services, []Affected{{ID: b}}) {
		t.Fatal(all, err)
	}
	if err := d.DeleteMaintenance(ctx, m.ID); err != nil {
		t.Fatal(err)
	}
	if err := d.DeleteMaintenance(ctx, m.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}
