package api

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Vide0Master/viy/internal/aggregator/updates"
)

var updateRoutes = []struct{ method, path string }{
	{"GET", "/api/updates"}, {"PUT", "/api/updates"}, {"POST", "/api/updates/check"}, {"GET", "/api/updates/changelog"},
}

func (e *env) updatesView(t *testing.T, method, path, body string) updates.View {
	t.Helper()
	res, got := e.do(t, method, path, body)
	var v updates.View
	if res.StatusCode != 200 || res.Header.Get("Cache-Control") != "no-store" || json.Unmarshal([]byte(got), &v) != nil {
		t.Fatalf("%s %s: %d %s", method, path, res.StatusCode, got)
	}
	return v
}

func TestUpdatesNeedSession(t *testing.T) {
	e := setup(t)
	e.register(t)
	e.updatesView(t, "POST", "/api/updates/check", "")
	asked := e.githubCalls.Load()
	e.expect(t, "POST", "/api/logout", "", 204, "")
	for _, r := range updateRoutes {
		e.expect(t, r.method, r.path, `{"enabled":false}`, 401, `"unauthorized"`)
	}
	_, public := e.do(t, "GET", "/api/public", "")
	if e.githubCalls.Load() != asked || strings.Contains(public, "latest") || strings.Contains(public, "0.2.0") {
		t.Fatal(e.githubCalls.Load(), public)
	}
}

func TestUpdatesFlow(t *testing.T) {
	e := setup(t)
	e.register(t)
	if v := e.updatesView(t, "GET", "/api/updates", ""); !v.Enabled || v.Installed != "0.1.0" || v.Latest != "" {
		t.Fatalf("%+v", v)
	}
	if v := e.updatesView(t, "POST", "/api/updates/check", ""); v.Latest != "0.2.0" {
		t.Fatalf("%+v", v)
	}
	e.expect(t, "GET", "/api/updates/changelog", "", 200, `{"text":"# Changelog\n"}`)
	e.expect(t, "PUT", "/api/updates", `{}`, 400, `"bad_request"`)
	if v := e.updatesView(t, "PUT", "/api/updates", `{"enabled":false}`); v.Enabled || v.Latest != "" {
		t.Fatalf("%+v", v)
	}
	e.expect(t, "POST", "/api/updates/check", "", 409, `"checks_off"`)
}
