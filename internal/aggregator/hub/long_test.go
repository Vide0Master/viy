package hub

import (
	"strings"
	"testing"
	"unicode/utf8"

	viyv1 "github.com/Vide0Master/viy/gen/viy/v1"
)

func TestWhatAnAgentSaysIsCut(t *testing.T) {
	e, m := withMonitor(t, 1)
	s := e.open(t, token)
	long := strings.Repeat("ё", 5000)
	greeting := hello(e.clock.Now())
	h := greeting.GetHello()
	h.Hostname, h.Os, h.Version = long, long, long
	h.Modules = []string{long, "b", "c", "d", "e", "f", "g", "h", "i", "j"}
	h.State = &viyv1.SettingsState{Error: long, Settings: &viyv1.Settings{Server: long, Fingerprint: long, DockerExclude: []string{long}}, Containers: append([]string{long}, make([]string, 600)...)}
	send(t, s, greeting)
	recv(t, s)
	a := e.hub.Agents()[0]
	for _, v := range []string{a.Hostname, a.OS, a.Version, a.Modules[0], a.SettingsError, a.Settings.Server, a.Settings.Fingerprint, a.Settings.DockerExclude[0]} {
		if n := utf8.RuneCountInString(v); n > 500 || n == 0 {
			t.Error(n)
		}
	}
	if len(a.Containers) > 500 || utf8.RuneCountInString(a.Containers[0]) > 128 {
		t.Error(len(a.Containers))
	}
	if len(a.Modules) > 8 {
		t.Error(len(a.Modules))
	}
	r := results(1, 1)
	r.GetBatch().Results[0].Error = long
	r.GetBatch().Results[0].Container = &viyv1.Container{State: long}
	send(t, s, r)
	eventually(t, func() bool { return m.reported() == 1 })
	m.mu.Lock()
	got := m.results[0]
	m.mu.Unlock()
	if utf8.RuneCountInString(got.Error) > 200 || utf8.RuneCountInString(got.Container.State) > 32 {
		t.Error(utf8.RuneCountInString(got.Error), utf8.RuneCountInString(got.Container.State))
	}
}
