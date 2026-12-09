package notify

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/Vide0Master/viy/internal/aggregator/db"
)

func (e *env) incident(title, text string) *db.Incident {
	e.t.Helper()
	i := &db.Incident{Title: title, Services: []db.Affected{{ID: e.service.ID}}}
	e.check(e.db.CreateIncident(context.Background(), i, db.Update{At: e.now.Unix(), Stage: "investigating", Text: text}))
	return i
}

func TestIncidentIsSentPinnedAndItsPinNoteDeleted(t *testing.T) {
	e := bound(t)
	i := e.incident("Lag", "looking")
	e.wait(5e9)
	sent := e.tg.Sent()
	if len(sent) != 1 || !strings.Contains(sent[0].Text, "Lag") || !strings.Contains(sent[0].Text, "looking") {
		t.Fatalf("sent %+v", sent)
	}
	if got := e.tg.Pinned(); !slices.Equal(got, []int64{sent[0].ID}) {
		t.Fatalf("pinned %v", got)
	}
	// The note "bot pinned a message" is the one thing taken away.
	if got := e.tg.Deleted(); len(got) != 1 || got[0].ID != 1001 {
		t.Fatalf("deleted %+v", got)
	}
	e.wait(10e9)
	if len(e.tg.Sent()) != 1 || len(e.tg.Edited()) != 0 {
		t.Fatal("nothing changed, nothing is said again")
	}
	_ = i
}

func TestIncidentUpdateEditsAndEndSendsAnother(t *testing.T) {
	e := bound(t)
	i := e.incident("Lag", "looking")
	e.wait(5e9)
	e.check(e.db.AddUpdate(context.Background(), i.ID, db.Update{At: e.now.Unix(), Stage: "identified", Text: "found it"}))
	e.wait(5e9)
	if ed := e.tg.Edited(); len(ed) != 1 || ed[0].ID != 1 || !strings.Contains(ed[0].Text, "found it") {
		t.Fatalf("edited %+v", ed)
	}
	e.check(e.db.AddUpdate(context.Background(), i.ID, db.Update{At: e.now.Unix(), Stage: "resolved", Text: "fixed"}))
	e.wait(5e9)
	sent := e.tg.Sent()
	if len(sent) != 2 || !strings.Contains(sent[1].Text, "Lag") || sent[1].Reply != 1 {
		t.Fatalf("sent %+v", sent)
	}
	// The first message now says it is over.
	if ed := e.tg.Edited(); len(ed) != 2 || ed[1].ID != 1 || !strings.Contains(ed[1].Text, "✅") {
		t.Fatalf("edited %+v", ed)
	}
	if !slices.Equal(e.tg.Unpinned(), []int64{1}) {
		t.Fatalf("unpinned %v", e.tg.Unpinned())
	}
	e.wait(10e9)
	if len(e.tg.Sent()) != 2 {
		t.Fatal("the end is told once")
	}
}

func TestResolvedIncidentNobodyHeardOfStaysUnsaid(t *testing.T) {
	e := bound(t)
	i := e.incident("Old", "x")
	e.check(e.db.AddUpdate(context.Background(), i.ID, db.Update{At: e.now.Unix(), Stage: "resolved", Text: "done"}))
	e.wait(5e9)
	e.sent()
}

func TestMaintenanceIsAnnouncedThenFinished(t *testing.T) {
	e := bound(t)
	m := &db.Maintenance{Title: "Disks", Description: "d", Start: e.now.Unix(), Services: []db.Affected{{ID: e.service.ID}},
		Deadlines: []db.Deadline{{At: e.now.Unix() + 3600, Message: "soon"}}}
	e.check(e.db.SaveMaintenance(context.Background(), m))
	e.wait(5e9)
	sent := e.tg.Sent()
	if len(sent) != 1 || !strings.Contains(sent[0].Text, "Disks") || len(e.tg.Pinned()) != 1 {
		t.Fatalf("sent %+v pinned %v", sent, e.tg.Pinned())
	}
	e.check(e.db.FinishMaintenance(context.Background(), m.ID, e.now.Unix()))
	e.wait(5e9)
	if len(e.tg.Sent()) != 2 || e.tg.Sent()[1].Reply != 1 || len(e.tg.Unpinned()) != 1 {
		t.Fatalf("sent %+v unpinned %v", e.tg.Sent(), e.tg.Unpinned())
	}
	if ed := e.tg.Edited(); len(ed) != 1 || !strings.Contains(ed[0].Text, "✅") {
		t.Fatalf("edited %+v", ed)
	}
}

func TestMaintenanceNotYetAnnouncedIsNotSent(t *testing.T) {
	e := bound(t)
	m := &db.Maintenance{Title: "Later", Description: "d", Start: e.now.Unix() + 7200, Notice: 600, Services: []db.Affected{{ID: e.service.ID}},
		Deadlines: []db.Deadline{{At: e.now.Unix() + 9000}}}
	e.check(e.db.SaveMaintenance(context.Background(), m))
	e.wait(5e9)
	e.sent()
}

func TestNoticeSurvivesRestart(t *testing.T) {
	e := bound(t)
	e.incident("Lag", "looking")
	e.wait(5e9)
	e.start()
	e.wait(5e9)
	if len(e.tg.Sent()) != 1 {
		t.Fatalf("sent %+v", e.tg.Sent())
	}
}

func TestUpdateWithoutTextHasNoDash(t *testing.T) {
	e := bound(t)
	e.incident("Lag", "")
	e.wait(5e9)
	if got := e.tg.Sent()[0].Text; strings.Contains(got, "—") {
		t.Fatalf("%q", got)
	}
}
