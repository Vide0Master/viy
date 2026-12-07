package monitor

import (
	"testing"
	"time"

	"github.com/Vide0Master/viy/internal/aggregator/db"
)

func TestMaintenanceWindowMarksServiceAndSpareBanner(t *testing.T) {
	e := setup()
	e.run(5, false, false, false)
	from := e.now.Unix()
	e.m.SetMaintenance([]db.Maintenance{{Start: from, End: from + 60, Services: []db.Affected{{ID: 10}}}})
	s := e.m.Snapshot(map[string]bool{"alpha": true})
	// What the checks say is kept; the banner no longer counts it.
	if !s.Services[0].Maintenance || s.Services[0].Auto != down || s.Banner != "maintenance" {
		t.Fatalf("%+v %s", s.Services[0], s.Banner)
	}
	e.now = e.now.Add(time.Minute) // the end itself is outside
	if s = e.m.Snapshot(map[string]bool{"alpha": true}); s.Services[0].Maintenance || s.Banner == "maintenance" {
		t.Fatalf("%+v %s", s.Services[0], s.Banner)
	}
}
