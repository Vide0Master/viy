package history

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/Vide0Master/viy/internal/aggregator/db"
)

var ctx = context.Background()

type env struct {
	d   *db.DB
	r   *Recorder
	now time.Time
}

func setup(t *testing.T) *env {
	t.Helper()
	d, err := db.Open(filepath.Join(t.TempDir(), "viy.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	e := &env{d: d, now: time.Date(2026, 12, 6, 12, 30, 0, 0, time.UTC)}
	e.r = New(d, func() time.Time { return e.now })
	return e
}

func (e *env) add(ago time.Duration, v float64, ok bool) { e.r.Add("s", e.now.Add(-ago), v, ok) }

func (e *env) get(t *testing.T, span string) []Point {
	t.Helper()
	got, err := e.r.Range(ctx, "s", span)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestTiers(t *testing.T) {
	e := setup(t)
	e.add(3*time.Hour, 100, true)
	e.add(30*time.Minute, 40, true)
	e.add(70*time.Second, 10, true)
	e.add(65*time.Second, 30, true)
	e.add(2*time.Second, 0, false)

	fresh := e.get(t, "5m")
	if len(fresh) != 3 || fresh[0].Avg != 10 || fresh[2].Fails != 1 || fresh[2].N != 0 {
		t.Fatalf("5m %+v", fresh)
	}
	minutes := e.get(t, "1h")
	if len(minutes) != 3 || minutes[1].Min != 10 || minutes[1].Max != 30 || minutes[1].Avg != 20 || minutes[1].N != 2 {
		t.Fatalf("1h %+v", minutes)
	}
	day := e.get(t, "24h")
	if len(day) != 2 || day[0].Avg != 100 || day[1].N != 3 || day[1].Fails != 1 {
		t.Fatalf("24h %+v", day)
	}
	if _, err := e.r.Range(ctx, "s", "2y"); err == nil {
		t.Fatal("unknown span accepted")
	}
}

// Hours must read the same before and after they reach the database, and never count twice.
func TestFlushAddsOnce(t *testing.T) {
	e := setup(t)
	e.add(time.Minute, 10, true)
	before := e.get(t, "24h")
	for range 3 {
		if err := e.r.Flush(ctx); err != nil {
			t.Fatal(err)
		}
	}
	after := e.get(t, "24h")
	if len(before) != 1 || len(after) != 1 || before[0] != after[0] || after[0].N != 1 {
		t.Fatalf("%+v %+v", before, after)
	}
	e.add(time.Second, 20, true)
	if got := e.get(t, "24h"); got[0].N != 2 || got[0].Avg != 15 {
		t.Fatalf("%+v", got)
	}
}

func TestOldAndAbsurdResults(t *testing.T) {
	e := setup(t)
	e.add(100*24*time.Hour, 1, true) // older than the history is kept
	e.add(-time.Hour, 1, true)       // from the future
	e.add(2*time.Hour, 1, true)      // replayed by an agent that was offline
	if len(e.get(t, "5m")) != 0 || len(e.get(t, "1h")) != 0 {
		t.Fatal("an old result reached the fresh tiers")
	}
	if got := e.get(t, "90d"); len(got) != 1 || got[0].N != 1 {
		t.Fatalf("%+v", got)
	}
}

func TestLongSpansAreGrouped(t *testing.T) {
	e := setup(t)
	for h := range 90 * 24 {
		e.add(time.Duration(h)*time.Hour, 5, true)
		if h%500 == 0 {
			if err := e.r.Flush(ctx); err != nil {
				t.Fatal(err)
			}
		}
	}
	for span, most := range map[string]int{"24h": 25, "7d": 169, "30d": 361, "90d": 361} {
		if n := len(e.get(t, span)); n == 0 || n > most {
			t.Fatal(span, n)
		}
	}
}

func TestMemorySurvivesARestart(t *testing.T) {
	e := setup(t)
	e.add(time.Second, 10, true)
	path := filepath.Join(t.TempDir(), "history.gob")
	if err := e.r.Close(ctx, path); err != nil {
		t.Fatal(err)
	}
	again := New(e.d, func() time.Time { return e.now.Add(10 * time.Second) })
	again.Load(path)
	for _, span := range []string{"5m", "1h", "24h"} {
		if got, err := again.Range(ctx, "s", span); err != nil || len(got) != 1 || got[0].N != 1 {
			t.Fatal(span, got, err)
		}
	}
	// The file is used once: after a crash it would be stale.
	third := New(e.d, func() time.Time { return e.now })
	third.Load(path)
	if got, _ := third.Range(ctx, "s", "5m"); len(got) != 0 {
		t.Fatal(got)
	}
}
