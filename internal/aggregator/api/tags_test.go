package api

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestTagsGroupServicesForTheAdminOnly(t *testing.T) {
	e := setup(t)
	e.withService(t)
	e.expect(t, "POST", "/api/tags", `{"name":" hush-tag ","services":[1,99]}`, 201, `"name":"hush-tag"`)
	e.expect(t, "GET", "/api/config", "", 200, `"tags":[{"id":1,"name":"hush-tag","services":[1]}]`)
	e.expect(t, "GET", "/api/config", "", 200, `"tags":[1]`)
	// Renaming keeps what it holds.
	e.expect(t, "PUT", "/api/tags/1", `{"name":"quiet","services":[1]}`, 200, `"services":[1]`)
	for _, wrong := range []string{`{"name":""}`, `{"name":"QUIET"}`, `{"name":"` + strings.Repeat("a", 41) + `"}`} {
		e.expect(t, "POST", "/api/tags", wrong, 400, `"name"`)
	}
	// A template keeps the tag itself.
	e.expect(t, "POST", "/api/templates", `{"kind":"incident","title":"x","stage":"reported","tags":[{"id":1,"status":0}],"overrides":[{"id":1,"status":1}]}`, 201, `"tags":[{"id":1`)
	e.expect(t, "POST", "/api/templates", `{"kind":"incident","title":"x","stage":"reported","tags":[{"id":1,"status":999}]}`, 400, `"status"`)
	if _, body := e.do(t, "GET", "/api/public", ""); strings.Contains(body, "quiet") || strings.Contains(body, `"tags"`) {
		t.Fatal("visitors see tags", body)
	}
	_, file := e.do(t, "GET", "/api/config/export", "")
	e.expect(t, "DELETE", "/api/tags/1", "", 204, "")
	e.expect(t, "GET", "/api/config", "", 200, `"tags":[]`)
	e.expect(t, "POST", "/api/config/import", file, 200, "")
	e.expect(t, "GET", "/api/config", "", 200, `"name":"quiet","services":[1]`)
	for i := range 49 {
		e.create(t, "tags", fmt.Sprintf(`{"name":"t%d"}`, i))
	}
	e.expect(t, "POST", "/api/tags", `{"name":"one too many"}`, 400, `"tags"`)
	// A file of an earlier version knows no tags and leaves them alone.
	e.expect(t, "POST", "/api/config/import", withoutTags(t, file), 200, "")
	e.expect(t, "GET", "/api/config", "", 200, `"name":"quiet","services":[1]`)
}

func withoutTags(t *testing.T, file string) string {
	t.Helper()
	var all map[string]any
	if err := json.Unmarshal([]byte(file), &all); err != nil {
		t.Fatal(err)
	}
	delete(all, "tags")
	for _, s := range all["services"].([]any) {
		delete(s.(map[string]any), "tags")
	}
	out, err := json.Marshal(all)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}
