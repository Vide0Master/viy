package history

import (
	"slices"
	"testing"
	"time"

	"github.com/Vide0Master/viy/internal/aggregator/db"
)

func TestDaysAreCutIntoParts(t *testing.T) {
	now := time.Date(2026, 12, 7, 3, 0, 0, 0, time.UTC)
	at := func(day, hour int) int64 { return time.Date(2026, 12, day, hour, 0, 0, 0, time.UTC).Unix() }
	days, _ := Days([]db.Event{
		{Status: 4, Effect: "ok", At: at(5, 0)},
		{Status: 1, Effect: "outage", At: at(6, 2), Cause: "code", Detail: "502"},
		{Status: 4, Effect: "ok", At: at(6, 3)},
	}, 2, now)
	want := []Part{{0, 7200, 4, "", ""}, {7200, 10800, 1, "code", "502"}, {10800, 86400, 4, "", ""}}
	if !slices.Equal(days[0].Parts, want) || !slices.Equal(days[1].Parts, []Part{{0, 10800, 4, "", ""}}) {
		t.Fatalf("%+v", days)
	}
	var flapping []db.Event
	for i := range 500 {
		flapping = append(flapping, db.Event{Status: int64(1 + i%2), Effect: "ok", At: at(6, 0) + int64(i*60)})
	}
	days, _ = Days(flapping, 2, now)
	if p := days[0].Parts; len(p) > maxParts || p[0].From != 0 || p[len(p)-1].To != 86400 {
		t.Fatal(len(p), p)
	}
}
