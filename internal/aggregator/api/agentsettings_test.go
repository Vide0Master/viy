package api

import (
	"strings"
	"testing"
	"time"

	viyv1 "github.com/Vide0Master/viy/gen/viy/v1"
)

func TestSettingsReachTheAgent(t *testing.T) {
	e := setup(t)
	e.register(t)
	token, _ := e.createAgent(t, "alpha")
	path := "/api/agents/alpha/settings"
	e.expect(t, "GET", path, "", 200, `{"reported":null,"dictated":null,"error":""}`)
	s := e.connectAgent(t, token)
	state := &viyv1.SettingsState{Error: "cannot write", Modules: []string{"checks"},
		Settings: &viyv1.Settings{Server: "old.example.com:9443", IntervalS: 1, Host: true, Checks: true}}
	if err := s.Send(&viyv1.AgentMessage{Msg: &viyv1.AgentMessage_SettingsState{SettingsState: state}}); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		_, body := e.do(t, "GET", path, "")
		if strings.Contains(body, `"server":"old.example.com:9443"`) && strings.Contains(body, `"error":"cannot write"`) {
			break
		}
		if time.Now().After(end) {
			t.Fatal(body)
		}
	}
	body := `{"server":"new.example.com:9443","fingerprint":"","interval":7,"host":false,"checks":true,"docker":true,"dockerExclude":["db"]}`
	e.expect(t, "PUT", path, body, 204, "")
	nextList(t, s)
	m, err := s.Recv()
	got := m.GetSettings()
	if err != nil || got == nil || got.Server != "new.example.com:9443" || got.IntervalS != 7 || got.Host || !got.Docker || len(got.DockerExclude) != 1 {
		t.Fatal(m, err)
	}
	e.expect(t, "GET", path, "", 200, `"dictated":{"server":"new.example.com:9443"`)
	e.expect(t, "PUT", path, `{"server":"x","interval":7}`, 400, `"server"`)
	e.expect(t, "PUT", "/api/agents/nobody/settings", body, 404, `"not_found"`)
	e.expect(t, "GET", "/api/agents/nobody/settings", "", 404, `"not_found"`)
	e.expect(t, "DELETE", path, "", 204, "")
	e.expect(t, "GET", path, "", 200, `"dictated":null`)
	// The connected agent is told at once that its file rules again.
	nextList(t, s)
	if m, err := s.Recv(); err != nil || !m.GetSettings().GetReleased() {
		t.Fatal(m, err)
	}
	e.expect(t, "POST", "/api/logout", "", 204, "")
	for _, method := range []string{"GET", "PUT", "DELETE"} {
		e.expect(t, method, path, "{}", 401, "")
	}
}
