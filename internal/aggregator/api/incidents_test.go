package api

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestIncidentsAndMaintenanceForVisitors(t *testing.T) {
	e := setup(t)
	e.register(t)
	open, _ := e.watched(t, "history")
	incident := fmt.Sprintf(`{"title":"Broken disk","services":[{"id":%d}],"stage":"investigating","text":"looking"}`, open)
	e.expect(t, "POST", "/api/incidents", incident, 201, `"id":1`)
	e.expect(t, "POST", "/api/incidents", `{"title":"t","stage":"nope"}`, 400, `"stage"`)
	now := time.Now().Unix()
	window := func(from, to int64) string {
		return fmt.Sprintf(`{"title":"Move","description":"moving","start":%d,"deadlines":[{"at":%d}],"services":[{"id":%d}]}`, from, to, open)
	}
	e.expect(t, "POST", "/api/maintenance", window(now-60, now+3600), 201, `"id":1`)
	e.expect(t, "POST", "/api/maintenance", window(now-7200, now-3600), 201, `"id":2`)
	e.expect(t, "GET", "/api/incidents", "", 200, `"description":"moving"`)

	page := e.expect(t, "GET", "/api/public", "", 200, `"banner":"maintenance"`)
	for _, want := range []string{`"title":"Broken disk"`, `"stage":"investigating"`, `"services":[{"id":1,"name":"site history","page":true}]`, `"description":"moving"`, `"maintenance":true`} {
		if !strings.Contains(page, want) {
			t.Fatal(want, page)
		}
	}
	var got struct{ Maintenance []struct{ ID int64 } }
	if err := json.Unmarshal([]byte(page), &got); err != nil || len(got.Maintenance) != 1 { // the finished window is gone
		t.Fatal(page, err)
	}
	if strings.Contains(page, "secret.internal") || strings.Contains(page, "alpha") {
		t.Fatal(page)
	}
	for _, want := range []string{`"maintenance":true`, `"title":"Broken disk"`, `"description":"moving"`} {
		e.expect(t, "GET", fmt.Sprintf("/api/public/services/%d?range=1h", open), "", 200, want)
	}

	e.expect(t, "POST", "/api/incidents/1/updates", `{"stage":"resolved","text":"mended"}`, 204, "")
	if page = e.expect(t, "GET", "/api/public", "", 200, ""); strings.Contains(page, "Broken disk") {
		t.Fatal(page)
	}
	e.expect(t, "GET", "/api/public/events", "", 200, `"text":"mended"`)
	e.expect(t, "PUT", "/api/incidents/1", `{"title":"Disk","services":[]}`, 204, "")
	e.expect(t, "DELETE", "/api/maintenance/1", "", 204, "")
	if page = e.expect(t, "GET", "/api/public", "", 200, ""); strings.Contains(page, `"maintenance":true`) {
		t.Fatal(page)
	}
	e.expect(t, "DELETE", "/api/incidents/1", "", 204, "")
	e.expect(t, "DELETE", "/api/incidents/1", "", 404, `"not_found"`)

	e.expect(t, "POST", "/api/logout", "", 204, "")
	for _, p := range [][2]string{{"GET", "/api/incidents"}, {"POST", "/api/incidents"}, {"PUT", "/api/incidents/1"},
		{"POST", "/api/incidents/1/updates"}, {"DELETE", "/api/incidents/1"}, {"POST", "/api/maintenance"}, {"DELETE", "/api/maintenance/2"}} {
		e.expect(t, p[0], p[1], "{}", 401, "")
	}
}

func TestMaintenanceWarnsOnlyAsLongBeforeAsAsked(t *testing.T) {
	e := setup(t)
	e.register(t)
	open, _ := e.watched(t, "history")
	now := time.Now().Unix()
	plan := func(description string, notice int64) string {
		return fmt.Sprintf(`{"title":"w","description":%q,"start":%d,"notice":%d,"services":[{"id":%d}],"deadlines":[]}`, description, now+7200, notice, open)
	}
	e.expect(t, "POST", "/api/maintenance", plan("always", 0), 201, "")
	e.expect(t, "POST", "/api/maintenance", plan("soon", 86400), 201, "")
	e.expect(t, "POST", "/api/maintenance", plan("later", 3600), 201, "")
	e.expect(t, "POST", "/api/maintenance", plan("bad", -1), 400, "notice")
	page := e.expect(t, "GET", "/api/public", "", 200, `"always"`)
	if !strings.Contains(page, `"soon"`) || strings.Contains(page, `"later"`) {
		t.Fatal(page)
	}
	e.expect(t, "GET", "/api/incidents", "", 200, `"notice":3600`)
}
