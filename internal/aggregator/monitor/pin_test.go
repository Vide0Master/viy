package monitor

import (
	"testing"

	"github.com/Vide0Master/viy/internal/aggregator/db"
)

// The statuses of defs(), numbered from 1.
const (
	slowID  = 2
	upID    = 4
	worksID = 5
)

func TestIncidentBeatsMaintenanceBeatsHandBeatsChecks(t *testing.T) {
	e := setup()
	capable := map[string]bool{"alpha": true}
	e.run(5, true)
	services := e.m.services
	services[0].Manual = slowID
	state := func() ServiceState { return e.m.Snapshot(capable).Services[0] }
	if s := state(); s.Status != slowID || s.Source != "manual" || s.Auto != upID || !s.Settled {
		t.Fatalf("%+v", s)
	}
	at := e.now.Unix()
	e.m.SetMaintenance([]db.Maintenance{{Description: "disks", Start: at, Deadlines: []db.Deadline{{At: at - 1}, {At: at + 60, Message: "longer"}}, Services: []db.Affected{{ID: 10}}}})
	if s := state(); s.Status != worksID || !s.Maintenance || s.Detail != "longer" {
		t.Fatalf("%+v", s)
	}
	stage := func(stage string) {
		e.m.SetIncidents([]db.Incident{
			{Title: "a", Services: []db.Affected{{ID: 10, Status: slowID}}, Updates: []db.Update{{Stage: stage}}},
			{Title: "b", Services: []db.Affected{{ID: 10, Status: down}}, Updates: []db.Update{{Stage: stage, Text: "looking"}}},
		})
	}
	stage("investigating")
	if s := state(); s.Status != down || s.Source != "incident" || s.Maintenance || s.Detail != "b: looking" {
		t.Fatalf("%+v", s)
	}
	stage("resolved")
	if s := state(); s.Source != "maintenance" {
		t.Fatalf("%+v", s)
	}
}

func TestHandSetStatusIsReleasedByAGoodAnswer(t *testing.T) {
	e := setup()
	var released []int64
	e.m.Release = func(id int64) { released = append(released, id) }
	e.m.services[0].Manual, e.m.services[0].ManualUntilData = upID, true
	e.run(5, false, false, false)
	if s := e.m.Snapshot(map[string]bool{"alpha": true}).Services[0]; s.Source != "manual" || len(released) != 0 {
		t.Fatalf("%+v %v", s, released)
	}
	e.run(5, true)
	if s := e.m.Snapshot(map[string]bool{"alpha": true}).Services[0]; s.Source != "" || len(released) != 1 || released[0] != 10 {
		t.Fatalf("%+v %v", s, released)
	}
}
