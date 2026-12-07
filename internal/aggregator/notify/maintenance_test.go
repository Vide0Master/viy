package notify

import (
	"context"
	"testing"

	"github.com/Vide0Master/viy/internal/aggregator/db"
)

func (e *env) maintain(minutes int64) {
	e.t.Helper()
	from := e.now.Unix()
	e.mon.SetMaintenance([]db.Maintenance{{Start: from, End: from + 60*minutes, Services: []db.Affected{{ID: e.service.ID}}}})
}

func TestSilentDuringMaintenance(t *testing.T) {
	e := bound(t)
	e.maintain(2)
	e.report(false, 0, 6)
	e.sent()
	// Still broken when the window ends: now it is news.
	e.report(false, 0, 10)
	e.sent(isDown)
}

func TestBrokenAndMendedUnderMaintenanceSaysNothing(t *testing.T) {
	e := bound(t)
	e.maintain(2)
	e.report(false, 0, 4)
	e.report(true, 10, 12)
	e.sent()
}

func TestBindingDuringMaintenanceReportsWhatStaysBroken(t *testing.T) {
	e := blank(t)
	e.maintain(1)
	for range 3 {
		e.feed(false, 0)
	}
	e.bind(chat, seed(e.n.o.Snapshot()))
	e.n.Step(context.Background())
	e.sent()
	e.report(false, 0, 6)
	e.sent(isDown)
}
