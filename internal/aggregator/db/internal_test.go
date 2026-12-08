package db

import (
	"errors"
	"testing"

	"github.com/Vide0Master/viy/internal/status"
)

func refused(err error, field string) bool {
	var bad Invalid
	return errors.As(err, &bad) && bad == Invalid{field}
}

func TestInternalStatusIsAWarning(t *testing.T) {
	d := temp(t)
	for _, name := range []string{"up", "down"} {
		s := builtin(t, d, name)
		s.Internal = true
		if err := d.SaveStatus(ctx, &s); !refused(err, "internal") {
			t.Fatal(name, err)
		}
	}
	s := builtin(t, d, "expiring")
	s.Internal = true
	if err := d.SaveStatus(ctx, &s); err != nil || !builtin(t, d, "expiring").Internal {
		t.Fatal(err)
	}
	if got := status.Public([]status.Status{{ID: 1}, s, {ID: 2}}); len(got) != 2 || got[1].ID != 2 {
		t.Fatal(got)
	}
}

func TestInternalCheck(t *testing.T) {
	d := temp(t)
	hidden := httpCheck()
	hidden.Internal = true
	s := service(hidden)
	if err := d.SaveService(ctx, &s); !refused(err, "internal") {
		t.Fatal(err)
	}
	s = service()
	save(t, d, &s)
	s = service(httpCheck(), httpCheck())
	save(t, d, &s)
	s.Checks[1].Internal = true
	save(t, d, &s)
	got := services(t, d)[1]
	if !got.Checks[1].Internal || got.Checks[0].Internal || got.Checks[1].Revision != 1 {
		t.Fatalf("%+v", got.Checks)
	}
}

func TestInternalSurvivesRestore(t *testing.T) {
	d := temp(t)
	w := builtin(t, d, "slow")
	w.Internal = true
	hidden := httpCheck()
	hidden.Internal = true
	s := service(httpCheck(), hidden)
	if err := d.SaveStatus(ctx, &w); err != nil {
		t.Fatal(err)
	}
	save(t, d, &s)
	file, err := d.Export(ctx)
	if err != nil {
		t.Fatal(err)
	}
	other := temp(t)
	if _, err := other.Restore(ctx, file); err != nil {
		t.Fatal(err)
	}
	if !builtin(t, other, "slow").Internal || !services(t, other)[0].Checks[1].Internal {
		t.Fatal("lost on restore")
	}
}
