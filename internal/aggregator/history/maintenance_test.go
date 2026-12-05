package history

import (
	"testing"
	"time"

	"github.com/Vide0Master/viy/internal/aggregator/db"
)

func TestMaintenanceIsAnEventThatSparesUptime(t *testing.T) {
	e := setup(t)
	id := e.service(t)
	tr := e.tracker(t)
	e.step(t, tr, 0, id, 3)
	for range 3 {
		e.now = e.now.Add(time.Second)
		s := shows(id, 1)
		s.Services[0].Maintenance = true
		if err := tr.Step(ctx, s); err != nil {
			t.Fatal(err)
		}
	}
	e.step(t, tr, time.Hour, id, 1)
	equal(t, e.events(t, id), 3, db.UnderMaintenance, 1)
	all, err := e.d.Events(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	// Up for one second, an hour of maintenance, then down from now: nothing of the hour counts.
	_, uptime := Days(all[id], 2, e.now)
	if uptime == nil || *uptime != 100 {
		t.Fatal(uptime)
	}
}
