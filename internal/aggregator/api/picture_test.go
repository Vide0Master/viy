package api

import (
	"strings"
	"testing"
)

// Visitors are shown a new picture at once, not after the next change of settings.
func TestAServicePictureReachesThePage(t *testing.T) {
	e := setup(t)
	e.register(t)
	e.expect(t, "POST", "/api/services", `{"name":"s","rule":"all","art":"banner","side":"center"}`, 201, "")
	e.expect(t, "PUT", "/api/brand/service-1", "\x89PNG\r\n\x1a\n0000", 204, "")
	e.expect(t, "GET", "/api/public", "", 200, `"logo":`)
	e.expect(t, "GET", "/api/public", "", 200, `"art":"banner","side":"center"`)
	e.expect(t, "DELETE", "/api/brand/service-1", "", 204, "")
	if _, body := e.do(t, "GET", "/api/public", ""); strings.Contains(body, `"logo":`) {
		t.Fatal(body)
	}
}
