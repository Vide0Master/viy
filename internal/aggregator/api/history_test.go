package api

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Vide0Master/viy/internal/aggregator/checklog"
	"github.com/Vide0Master/viy/internal/aggregator/db"
)

// watched creates a service with one check and gives it a day of history.
func (e *env) watched(t *testing.T, view string) (service, check int64) {
	t.Helper()
	e.createAgentOnce(t, "alpha")
	body := e.expect(t, "POST", "/api/services", `{"name":"site `+view+`","rule":"all","view":"`+view+`","checks":[
		{"type":"tcp","target":"secret.internal:22","agent":"alpha","interval":10,"timeout":2}]}`, 201, "")
	var s db.Service
	if err := json.Unmarshal([]byte(body), &s); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	e.options.History.Add(db.CheckSeries(s.Checks[0].ID), now.Add(-2*time.Second), 42, true)
	if err := e.db.AddEvent(t.Context(), db.Event{Service: s.ID, Status: 3, Effect: "ok", At: now.Add(-time.Hour).Unix()}); err != nil {
		t.Fatal(err)
	}
	return s.ID, s.Checks[0].ID
}

func (e *env) createAgentOnce(t *testing.T, name string) {
	t.Helper()
	if names, _ := e.db.Agents(t.Context()); len(names) == 0 {
		e.createAgent(t, name)
	}
}

func TestVisitorsSeeHistoryWithoutAddresses(t *testing.T) {
	e := setup(t)
	e.register(t)
	open, _ := e.watched(t, "history")
	closed, _ := e.watched(t, "status")
	e.expect(t, "POST", "/api/logout", "", 204, "")

	e.expect(t, "GET", "/api/public", "", 200, `"id":`+strconv.FormatInt(open, 10))
	all := e.expect(t, "GET", "/api/public/history", "", 200, `"pageDays":90`)
	var h struct {
		Services map[string]struct {
			Uptime *float64
			Days   []struct{ Date string }
		}
	}
	if err := json.Unmarshal([]byte(all), &h); err != nil {
		t.Fatal(err)
	}
	one := h.Services[strconv.FormatInt(open, 10)]
	if len(h.Services) != 1 || len(one.Days) != 90 || one.Uptime == nil || *one.Uptime != 100 {
		t.Fatal(all)
	}
	for _, span := range []string{"5m", "1h", "24h", "7d", "30d", "90d"} {
		got := e.expect(t, "GET", "/api/public/services/"+strconv.FormatInt(open, 10)+"?range="+span, "", 200, `"avg":42`)
		for _, secret := range []string{"secret.internal", "alpha", "target", "agent", "error"} {
			if strings.Contains(got+all, secret) {
				t.Fatal(span, secret, got)
			}
		}
	}
	// A service shown by status alone gives visitors nothing more, like one that does not exist.
	for _, id := range []string{strconv.FormatInt(closed, 10), "999", "x"} {
		e.expect(t, "GET", "/api/public/services/"+id+"?range=24h", "", 404, `"not_found"`)
	}
	e.expect(t, "GET", "/api/public/services/"+strconv.FormatInt(open, 10)+"?range=1h", "", 200, `"view":"history"`)
	e.expect(t, "GET", "/api/public/services/"+strconv.FormatInt(open, 10)+"?range=1y", "", 400, `"bad_request"`)
}

func TestAdminHistory(t *testing.T) {
	e := setup(t)
	e.register(t)
	id, _ := e.watched(t, "status")
	path := "/api/services/" + strconv.FormatInt(id, 10) + "/history?range=1h"
	e.expect(t, "GET", path, "", 200, `"target":"secret.internal:22"`)
	e.expect(t, "GET", path, "", 200, `"avg":42`)
	e.options.History.Add(db.AgentSeries("alpha", "host.cpu.percent"), time.Now(), 7, true)
	e.expect(t, "GET", "/api/agents/alpha/history?metric=host.cpu.percent&range=5m", "", 200, `"avg":7`)
	e.expect(t, "GET", "/api/history/settings", "", 200, `{"days":90,"pageDays":90}`)
	e.expect(t, "PUT", "/api/history/settings", `{"days":30,"pageDays":30}`, 204, "")
	e.expect(t, "PUT", "/api/history/settings", `{"days":30,"pageDays":31}`, 400, `"pageDays"`)
	e.expect(t, "GET", "/api/public/history", "", 200, `"pageDays":30`)
	e.expect(t, "POST", "/api/logout", "", 204, "")
	for _, p := range []string{path, "/api/agents/alpha/history?metric=host.cpu.percent&range=5m", "/api/history/settings"} {
		e.expect(t, "GET", p, "", 401, "")
	}
	e.expect(t, "PUT", "/api/history/settings", `{"days":1,"pageDays":30}`, 401, "")
}

func TestPastEvents(t *testing.T) {
	e := setup(t)
	e.register(t)
	open, _ := e.watched(t, "history")
	closed, _ := e.watched(t, "status")
	old := time.Now().AddDate(0, 0, -200).Unix()
	if err := e.db.AddEvent(t.Context(), db.Event{Service: open, Status: 1, Effect: "outage", At: old}); err != nil {
		t.Fatal(err)
	}
	e.expect(t, "POST", "/api/logout", "", 204, "")
	body := e.expect(t, "GET", "/api/public/events", "", 200, `"name":"site history"`)
	var out struct {
		Statuses []struct{ ID int64 }
		Events   []struct {
			Service, Status, At int64
			Name                string
		}
	}
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatal(err)
	}
	// The hidden service and what happened before the page's days stay out.
	if len(out.Events) != 1 || out.Events[0].Service != open || out.Events[0].Status != 3 || len(out.Statuses) != 1 || out.Statuses[0].ID != 3 {
		t.Fatal(closed, body)
	}
}

func TestVisitorsGetNothingOfAnInternalCheck(t *testing.T) {
	e := setup(t)
	e.register(t)
	e.createAgentOnce(t, "alpha")
	body := e.expect(t, "POST", "/api/services", `{"name":"s","rule":"all","checks":[
		{"type":"tcp","target":"a:1","agent":"alpha","interval":10,"timeout":2},
		{"type":"tcp","target":"b:1","agent":"alpha","interval":10,"timeout":2,"internal":true}]}`, 201, `"internal":true`)
	var s db.Service
	if err := json.Unmarshal([]byte(body), &s); err != nil {
		t.Fatal(err)
	}
	e.options.History.Add(db.CheckSeries(s.Checks[1].ID), time.Now().Add(-2*time.Second), 777, true)
	path := "/api/public/services/" + strconv.FormatInt(s.ID, 10) + "?range=1h"
	if got := e.expect(t, "GET", path, "", 200, `"points"`); strings.Contains(got, "777") {
		t.Fatal(got)
	}
}

func TestDaysViewShowsDaysButNoGraph(t *testing.T) {
	e := setup(t)
	e.register(t)
	days, _ := e.watched(t, "days")
	e.expect(t, "POST", "/api/logout", "", 204, "")
	id := strconv.FormatInt(days, 10)

	e.expect(t, "GET", "/api/public", "", 200, `"view":"days"`)
	all := e.expect(t, "GET", "/api/public/history", "", 200, `"pageDays":90`)
	if !strings.Contains(all, `"`+id+`":{`) {
		t.Fatal("day bars missing", all)
	}
	e.expect(t, "GET", "/api/public/events", "", 200, `"name":"site days"`)
	for _, span := range []string{"5m", "1h", "24h", "7d", "30d", "90d"} {
		got := e.expect(t, "GET", "/api/public/services/"+id+"?range="+span, "", 200, `"view":"days"`)
		if strings.Contains(got, `"avg"`) || strings.Contains(got, "secret.internal") {
			t.Fatal(span, got)
		}
	}
}

func TestAdminCheckLog(t *testing.T) {
	e := setup(t)
	e.register(t)
	_, check := e.watched(t, "status")
	path := "/api/checks/" + strconv.FormatInt(check, 10) + "/log"
	old := checklog.Entry{At: time.Now().Add(-time.Hour).UnixMilli(), Level: "error", Reason: "refused", Error: "connection refused"}
	if err := e.db.AddCheckLog(t.Context(), check, old); err != nil {
		t.Fatal(err)
	}
	body := e.expect(t, "GET", path, "", 200, `"reason":"refused"`)
	if !strings.HasPrefix(body, `[`) {
		t.Fatal(body)
	}
	e.expect(t, "GET", "/api/checks/999/log", "", 200, `[]`)
	e.expect(t, "GET", "/api/checks/x/log", "", 400, `"bad_request"`)
	e.expect(t, "POST", "/api/logout", "", 204, "")
	e.expect(t, "GET", path, "", 401, "")
}
