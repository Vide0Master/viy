package api

import (
	"strconv"
	"testing"
)

func TestTheTextOfAnUpdateCanBeCorrected(t *testing.T) {
	e := setup(t)
	e.withService(t)
	e.expect(t, "POST", "/api/incidents", `{"title":"Down","stage":"investigating","text":"lokking","services":[]}`, 201, `"id"`)
	e.expect(t, "GET", "/api/incidents", "", 200, `"updates":[{"id":1,`)
	e.expect(t, "PUT", "/api/incidents/1/updates/1", `{"text":"looking","stage":"resolved","at":5}`, 204, "")
	// Only the words change: when and at what stage it was said stay.
	for _, want := range []string{`"text":"looking"`, `"stage":"investigating"`} {
		e.expect(t, "GET", "/api/incidents", "", 200, want)
	}
	for _, wrong := range []string{"/api/incidents/2/updates/1", "/api/incidents/1/updates/" + strconv.Itoa(99), "/api/incidents/1/updates/x"} {
		e.expect(t, "PUT", wrong, `{"text":"x"}`, 404, "not_found")
	}
	e.expect(t, "POST", "/api/logout", "", 204, "")
	e.expect(t, "PUT", "/api/incidents/1/updates/1", `{"text":"x"}`, 401, "")
}
