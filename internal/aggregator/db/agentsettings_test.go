package db

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func plain() AgentSettings {
	return AgentSettings{Server: "viy.example.com:9443", Fingerprint: "sha256:" + strings.Repeat("a", 64), Interval: 5, Host: true, Checks: true}
}

func TestAgentSettingsLiveWithTheirAgent(t *testing.T) {
	d := temp(t)
	create(t, d, "alpha")
	if got, err := d.AgentSettings(ctx, "alpha"); err != nil || got != nil {
		t.Fatal(got, err)
	}
	want := plain()
	want.Docker, want.DockerExclude = true, []string{" db ", "", "web"}
	if err := d.SaveAgentSettings(ctx, "alpha", &want); err != nil {
		t.Fatal(err)
	}
	got, err := d.AgentSettings(ctx, "alpha")
	if err != nil || got == nil || !reflect.DeepEqual(*got, want) || !reflect.DeepEqual(got.DockerExclude, []string{"db", "web"}) {
		t.Fatalf("%+v %v", got, err)
	}
	want.Interval = 10
	if err := d.SaveAgentSettings(ctx, "alpha", &want); err != nil {
		t.Fatal(err)
	}
	if err := d.DeleteAgent(ctx, "alpha"); err != nil {
		t.Fatal(err)
	}
	create(t, d, "alpha")
	if got, _ := d.AgentSettings(ctx, "alpha"); got != nil {
		t.Fatal("a new agent inherited the settings", got)
	}
}

func TestAgentSettingsRefusals(t *testing.T) {
	d := temp(t)
	create(t, d, "alpha")
	for field, change := range map[string]func(*AgentSettings){
		"server":        func(s *AgentSettings) { s.Server = "viy.example.com" },
		"fingerprint":   func(s *AgentSettings) { s.Fingerprint = "abc" },
		"interval":      func(s *AgentSettings) { s.Interval = 0 },
		"dockerExclude": func(s *AgentSettings) { s.DockerExclude = []string{"no spaces"} },
	} {
		s := plain()
		change(&s)
		var invalid Invalid
		if err := d.SaveAgentSettings(ctx, "alpha", &s); !errors.As(err, &invalid) || invalid.Field != field {
			t.Fatal(field, err)
		}
	}
	for _, name := range []string{"beta", "Alpha"} {
		s := plain()
		if err := d.SaveAgentSettings(ctx, name, &s); !errors.Is(err, ErrNotFound) {
			t.Fatal(name, err)
		}
	}
	if err := d.DeleteAgentSettings(ctx, "alpha"); err != nil {
		t.Fatal(err)
	}
}
