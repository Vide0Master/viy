package db

import (
	"testing"

	"github.com/Vide0Master/viy/internal/aggregator/checklog"
)

func TestCheckLogIsStoredAndForgotten(t *testing.T) {
	d := temp(t)
	create(t, d, "alpha")
	s := Service{Name: "s", Rule: "all", Checks: []Check{{Type: "tcp", Target: "h:1", Agent: "alpha", Interval: 10, Timeout: 2}}}
	if err := d.SaveService(ctx, &s); err != nil {
		t.Fatal(err)
	}
	id := s.Checks[0].ID
	entry := func(at int64) checklog.Entry {
		return checklog.Entry{At: at * 1000, Level: "error", Ms: 7, Code: 503, Reason: "code", Error: "unexpected status 503"}
	}
	for check, at := range map[int64]int64{id: 100, 999: 100} {
		if err := d.AddCheckLog(ctx, check, entry(at)); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.AddCheckLog(ctx, id, entry(30)); err != nil {
		t.Fatal(err)
	}
	got, err := d.CheckLog(ctx, id, 0)
	if err != nil || len(got) != 2 || got[0].At != 30_000 || got[1] != entry(100) {
		t.Fatalf("%+v %v", got, err)
	}
	if got, _ := d.CheckLog(ctx, id, 50_000); len(got) != 1 {
		t.Fatal("since is milliseconds", got)
	}
	if err := d.Prune(ctx, 50); err != nil {
		t.Fatal(err)
	}
	// What is older than the retention goes, and so does the log of a check that is gone.
	if got, _ := d.CheckLog(ctx, id, 0); len(got) != 1 || got[0].At != 100_000 {
		t.Fatal(got)
	}
	if got, _ := d.CheckLog(ctx, 999, 0); len(got) != 0 {
		t.Fatal(got)
	}
}
