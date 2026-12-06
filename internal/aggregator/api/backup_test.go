package api

import (
	"os"
	"strings"
	"testing"
)

func TestConfigurationGoesOutAndComesBack(t *testing.T) {
	dir := t.TempDir()
	e := setupWith(t, func(o *Options) { o.Backups = dir })
	e.register(t)
	token, _ := e.createAgent(t, "alpha")
	id := e.create(t, "services", `{"name":"site","rule":"all","checks":[{"type":"tcp","target":"h:1","agent":"alpha","interval":10,"timeout":2}]}`)
	res, file := e.do(t, "GET", "/api/config/export", "")
	if res.StatusCode != 200 || !strings.Contains(res.Header.Get("Content-Disposition"), "attachment") || !strings.Contains(file, `"target":"h:1"`) {
		t.Fatal(res.StatusCode, res.Header, file)
	}
	for _, secret := range []string{token, email, "password", "token"} {
		if strings.Contains(file, secret) {
			t.Fatal(secret, file)
		}
	}
	e.expect(t, "DELETE", "/api/services/1", "", 204, "")
	e.expect(t, "POST", "/api/config/import", file, 200, `{"missingAgents":[]}`)
	e.expect(t, "GET", "/api/public", "", 200, `"name":"site"`)
	if list, err := os.ReadDir(dir); err != nil || len(list) != 1 || !strings.HasPrefix(list[0].Name(), "before-restore-") {
		t.Fatal(list, err)
	}
	e.expect(t, "POST", "/api/config/import", `{"viy":9}`, 400, `"viy"`)
	e.expect(t, "POST", "/api/config/import", `nonsense`, 400, `"bad_request"`)
	e.expect(t, "GET", "/api/public", "", 200, `"name":"site"`)
	_ = id
	e.expect(t, "POST", "/api/logout", "", 204, "")
	e.expect(t, "GET", "/api/config/export", "", 401, "")
	e.expect(t, "POST", "/api/config/import", file, 401, "")
}
