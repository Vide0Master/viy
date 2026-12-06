package db

import (
	"errors"
	"slices"
	"testing"

	"github.com/Vide0Master/viy/internal/status"
)

func TestGroupLook(t *testing.T) {
	d := temp(t)
	down := builtin(t, d, "down").ID
	g := Group{Name: "g"}
	if err := d.SaveGroup(ctx, &g); err != nil || g.Display != "expanded" || g.WorseThan != 0 {
		t.Fatal(g, err)
	}
	for field, bad := range map[string]Group{
		"display":   {Name: "g", Display: "sideways"},
		"worseThan": {Name: "g", Display: "worse", WorseThan: builtin(t, d, "nodata").ID},
	} {
		var invalid Invalid
		if err := d.SaveGroup(ctx, &bad); !errors.As(err, &invalid) || invalid.Field != field {
			t.Fatal(field, err)
		}
	}
	g.Display, g.WorseThan = "worse", down
	if err := d.SaveGroup(ctx, &g); err != nil {
		t.Fatal(err)
	}
	if got, err := d.Groups(ctx); err != nil || len(got) != 1 || got[0] != g {
		t.Fatal(got, err)
	}
	g.Display = "collapsed"
	if err := d.SaveGroup(ctx, &g); err != nil || g.WorseThan != 0 {
		t.Fatal(g, err)
	}
}

func TestMoveService(t *testing.T) {
	d := temp(t)
	g := Group{Name: "g"}
	if err := d.SaveGroup(ctx, &g); err != nil {
		t.Fatal(err)
	}
	a, b := named(t, d, "a"), named(t, d, "b")
	order := func() (out []int64) {
		for _, s := range services(t, d) {
			out = append(out, s.ID, s.Group)
		}
		return out
	}
	if err := d.MoveService(ctx, b, g.ID, []int64{b, a}); err != nil || !slices.Equal(order(), []int64{b, g.ID, a, 0}) {
		t.Fatal(order(), err)
	}
	// Refused as a whole: neither the group nor the order changes.
	if err := d.MoveService(ctx, b, 0, []int64{a}); err == nil {
		t.Fatal("a partial order was taken")
	}
	if err := d.MoveService(ctx, b, 999, []int64{a, b}); err == nil {
		t.Fatal("an unknown group was taken")
	}
	if !slices.Equal(order(), []int64{b, g.ID, a, 0}) {
		t.Fatal(order())
	}
	if err := d.MoveService(ctx, 999, 0, []int64{a, b}); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if err := d.MoveService(ctx, b, 0, []int64{a, b}); err != nil || !slices.Equal(order(), []int64{a, 0, b, 0}) {
		t.Fatal(order(), err)
	}
}

func TestRestoreRenumbersTheGroupThreshold(t *testing.T) {
	extra := status.Status{Name: "Extra", Icon: "info", Color: "#000000", Effect: status.OK, Condition: status.Condition{Kind: status.Success, Count: 1}}
	from := temp(t)
	if err := from.SaveStatus(ctx, &extra); err != nil {
		t.Fatal(err)
	}
	if err := from.SaveGroup(ctx, &Group{Name: "g", Display: "worse", WorseThan: extra.ID}); err != nil {
		t.Fatal(err)
	}
	file, err := from.Export(ctx)
	if err != nil {
		t.Fatal(err)
	}
	to := temp(t)
	other := extra
	other.ID, other.Name = 0, "Other" // takes the number "Extra" had
	if err := to.SaveStatus(ctx, &other); err != nil {
		t.Fatal(err)
	}
	if _, err := to.Restore(ctx, file); err != nil {
		t.Fatal(err)
	}
	got, err := to.Export(ctx)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(got.Statuses, func(s status.Status) bool { return s.Name == "Extra" })
	if len(got.Groups) != 1 || got.Groups[0].Display != "worse" || got.Groups[0].WorseThan != got.Statuses[i].ID {
		t.Fatal(got.Groups, got.Statuses)
	}
}
