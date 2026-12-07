package db

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/Vide0Master/viy/internal/status"
)

func statuses(t *testing.T, d *DB) []status.Status {
	t.Helper()
	s, err := d.Statuses(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func builtin(t *testing.T, d *DB, name string) status.Status {
	t.Helper()
	for _, s := range statuses(t, d) {
		if s.Builtin == name {
			return s
		}
	}
	t.Fatal("no builtin " + name)
	return status.Status{}
}

func invalid(t *testing.T, err error, field string) {
	t.Helper()
	var inv Invalid
	if !errors.As(err, &inv) || inv.Field != field {
		t.Fatalf("error %v, want invalid %q", err, field)
	}
}

func custom() status.Status {
	return status.Status{Name: "Closed", Translations: map[string]string{"ru": "Закрыт"}, Icon: "lock", Color: "#112233",
		Effect: status.Outage, Condition: status.Condition{Kind: status.Code, Count: 1, Codes: "403"}}
}

func TestBuiltinsSeededOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "viy.db")
	d := open(t, path)
	if n := len(statuses(t, d)); n != 6 {
		t.Fatal(n)
	}
	_ = d.Close()
	if n := len(statuses(t, open(t, path))); n != 6 {
		t.Fatal(n)
	}
}

func TestBuiltinRules(t *testing.T) {
	d := temp(t)
	for _, name := range []string{"down", "up", "nodata"} {
		if err := d.DeleteStatus(ctx, builtin(t, d, name).ID); !errors.Is(err, ErrBuiltin) {
			t.Fatal(name, err)
		}
	}
	if err := d.DeleteStatus(ctx, builtin(t, d, "slow").ID); err != nil {
		t.Fatal(err)
	}
	if err := d.DeleteStatus(ctx, 999); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	none := builtin(t, d, "nodata")
	none.Name, none.Color, none.Effect, none.Builtin = "?", "#000000", status.OK, "up"
	none.Condition = status.Condition{Kind: status.Success, Count: 1}
	if err := d.SaveStatus(ctx, &none); err != nil {
		t.Fatal(err)
	}
	if got := builtin(t, d, "nodata"); got.Name != "?" || got.Color != "#000000" || got.Effect != "" || got.Condition != (status.Condition{}) {
		t.Fatalf("%+v", got)
	}
}

func TestCustomStatus(t *testing.T) {
	d := temp(t)
	s := custom()
	if err := d.SaveStatus(ctx, &s); err != nil {
		t.Fatal(err)
	}
	all := statuses(t, d)
	if s.ID == 0 || all[0].ID != s.ID || all[0].Translations["ru"] != "Закрыт" || all[0].Condition != s.Condition || all[len(all)-1].Builtin != "nodata" {
		t.Fatalf("%+v", all)
	}
	for field, change := range map[string]func(*status.Status){
		"name":         func(s *status.Status) { s.Name = "  " },
		"translations": func(s *status.Status) { s.Translations = map[string]string{"de": "x"} },
		"color":        func(s *status.Status) { s.Color = "red" },
		"icon":         func(s *status.Status) { s.Icon = "<svg>" },
		"effect":       func(s *status.Status) { s.Effect = "bad" },
		"condition":    func(s *status.Status) { s.Condition.Count = 0 },
	} {
		bad := custom()
		change(&bad)
		invalid(t, d.SaveStatus(ctx, &bad), field)
	}
	missing := custom()
	missing.ID = 999
	if err := d.SaveStatus(ctx, &missing); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}

// Deleted ids are never given to another status, so nothing can inherit its meaning.
func TestStatusIDsNotReused(t *testing.T) {
	d := temp(t)
	first, second := custom(), custom()
	if err := d.SaveStatus(ctx, &first); err != nil {
		t.Fatal(err)
	}
	if err := d.DeleteStatus(ctx, first.ID); err != nil {
		t.Fatal(err)
	}
	if err := d.SaveStatus(ctx, &second); err != nil || second.ID == first.ID {
		t.Fatal(second.ID, err)
	}
}
