package api

import (
	"strings"
	"testing"
)

func TestTemplatesAreKeptForTheNextTime(t *testing.T) {
	e := setup(t)
	e.withService(t)
	e.expect(t, "POST", "/api/templates", `{"kind":"incident","title":" Down ","stage":"reported","text":"Looking","services":[{"id":1,"status":0}]}`, 201, `"title":"Down"`)
	e.expect(t, "POST", "/api/templates", `{"kind":"maintenance","title":"Update","description":"Offline","duration":5400,"notice":3600,"services":[]}`, 201, `"id":2`)
	e.expect(t, "GET", "/api/incidents", "", 200, `"templates":[{"id":1,"kind":"incident"`)
	e.expect(t, "PUT", "/api/templates/1", `{"kind":"incident","title":"Slow","stage":"monitoring"}`, 200, `"title":"Slow"`)
	e.expect(t, "PUT", "/api/templates/9", `{"kind":"incident","title":"Slow","stage":"monitoring"}`, 404, "not_found")
	for field, wrong := range map[string]string{
		"kind":        `{"kind":"other","title":"x"}`,
		"title":       `{"kind":"incident","title":"","stage":"reported"}`,
		"stage":       `{"kind":"incident","title":"x","stage":"no"}`,
		"text":        `{"kind":"incident","title":"x","stage":"reported","text":"` + strings.Repeat("a", 2001) + `"}`,
		"description": `{"kind":"maintenance","title":"x","description":"` + strings.Repeat("a", 2001) + `"}`,
		"duration":    `{"kind":"maintenance","title":"x","duration":-1}`,
		"notice":      `{"kind":"maintenance","title":"x","notice":-1}`,
		"status":      `{"kind":"incident","title":"x","stage":"reported","services":[{"id":1,"status":999}]}`,
	} {
		e.expect(t, "POST", "/api/templates", wrong, 400, `"`+field+`"`)
	}
	e.expect(t, "DELETE", "/api/templates/1", "", 204, "")
	e.expect(t, "DELETE", "/api/templates/1", "", 404, "")
	for range maxTemplatesLeft {
		e.expect(t, "POST", "/api/templates", `{"kind":"incident","title":"x","stage":"reported"}`, 201, "")
	}
	e.expect(t, "POST", "/api/templates", `{"kind":"incident","title":"x","stage":"reported"}`, 400, `"templates"`)
	e.expect(t, "POST", "/api/logout", "", 204, "")
	e.expect(t, "POST", "/api/templates", `{}`, 401, "")
}

const maxTemplatesLeft = 99 // one is already there
