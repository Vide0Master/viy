package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

const base = "server: localhost:9443\ntoken: abc\n"

func load(t *testing.T, content string) (Config, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "viy-agent.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return Load(path)
}

func TestDefaults(t *testing.T) {
	c, err := load(t, base)
	if err != nil {
		t.Fatal(err)
	}
	if c.Server != "localhost:9443" || c.Token != "abc" || c.Interval != time.Second || !c.Host.Enabled {
		t.Fatalf("got %+v", c)
	}
}

func TestHostCanBeDisabled(t *testing.T) {
	c, err := load(t, base+"interval: 15s\nfingerprint: sha256:x\nhost:\n  enabled: false\n")
	if err != nil {
		t.Fatal(err)
	}
	if c.Host.Enabled || c.Interval != 15*time.Second || c.Fingerprint != "sha256:x" {
		t.Fatalf("got %+v", c)
	}
}

func TestInvalid(t *testing.T) {
	for name, tc := range map[string]struct{ content, want string }{
		"missing server": {"token: abc\n", "server"},
		"missing token":  {"server: a:1\n", "token"},
		"empty file":     {"", "server"},
		"zero interval":  {base + "interval: 0s\n", "interval"},
		"short interval": {base + "interval: 500ms\n", "interval"},
		"unknown key":    {base + "intervl: 5s\n", "line"},
		"broken yaml":    {base + "host: [\n", "line"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := load(t, tc.content)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err %v, want %q", err, tc.want)
			}
		})
	}
}

func TestChecksDefaultOn(t *testing.T) {
	c, err := load(t, base)
	if err != nil || !c.Checks.Enabled {
		t.Fatal(c.Checks.Enabled, err)
	}
}

func TestChecksOff(t *testing.T) {
	c, err := load(t, base+"checks:\n  enabled: false\n")
	if err != nil || c.Checks.Enabled {
		t.Fatal(c.Checks.Enabled, err)
	}
}

// In Docker the three values come from .env and there is no file at all.
func TestEnvironmentWithoutFile(t *testing.T) {
	t.Setenv("VIY_SERVER", "a:1")
	t.Setenv("VIY_TOKEN", "abc")
	t.Setenv("VIY_FINGERPRINT", "sha256:x")
	c, err := Load(filepath.Join(t.TempDir(), "absent.yaml"))
	if err != nil || c.Server != "a:1" || c.Token != "abc" || c.Fingerprint != "sha256:x" || !c.Host.Enabled {
		t.Fatalf("got %+v, %v", c, err)
	}
}

func TestDockerIsOffUntilAsked(t *testing.T) {
	c, err := load(t, base)
	if err != nil || c.Docker.Enabled || c.Docker.Socket != "/var/run/docker.sock" {
		t.Fatalf("got %+v, %v", c.Docker, err)
	}
	if c, err = load(t, base+"docker:\n  enabled: true\n  socket: /run/x.sock\n"); err != nil || !c.Docker.Enabled || c.Docker.Socket != "/run/x.sock" {
		t.Fatalf("got %+v, %v", c.Docker, err)
	}
	absent := filepath.Join(t.TempDir(), "absent.yaml")
	t.Setenv("VIY_SERVER", "a:1")
	t.Setenv("VIY_TOKEN", "abc")
	t.Setenv("VIY_DOCKER", "true")
	if c, err = Load(absent); err != nil || !c.Docker.Enabled {
		t.Fatalf("got %+v, %v", c.Docker, err)
	}
	t.Setenv("VIY_DOCKER", "yes please")
	if _, err = Load(absent); err == nil || !strings.Contains(err.Error(), "VIY_DOCKER") {
		t.Fatal(err)
	}
}

// Once there is a file, the aggregator and the owner change it; .env must not undo that.
func TestFileWinsOverEnvironment(t *testing.T) {
	t.Setenv("VIY_TOKEN", "other")
	t.Setenv("VIY_DOCKER", "true")
	c, err := load(t, base)
	if err != nil || c.Token != "abc" || c.Docker.Enabled {
		t.Fatalf("got %+v, %v", c, err)
	}
	_, notes, err := Open(c.Path)
	if err != nil || len(notes) == 0 || !strings.Contains(strings.Join(notes, " "), "VIY_TOKEN") || strings.Contains(strings.Join(notes, " "), "other") {
		t.Fatal(notes, err)
	}
}

func TestEnvironmentCreatesTheFile(t *testing.T) {
	t.Setenv("VIY_SERVER", "a:1")
	t.Setenv("VIY_TOKEN", "abc")
	t.Setenv("VIY_FINGERPRINT", "sha256:x")
	path := filepath.Join(t.TempDir(), "agent.yaml")
	first, notes, err := Open(path)
	if err != nil || len(notes) != 0 {
		t.Fatal(notes, err)
	}
	t.Setenv("VIY_SERVER", "")
	t.Setenv("VIY_TOKEN", "")
	t.Setenv("VIY_FINGERPRINT", "")
	again, err := Load(path)
	if err != nil || !reflect.DeepEqual(first, again) {
		t.Fatalf("%+v\n%+v\n%v", first, again, err)
	}
}

// Without a mounted folder the agent keeps working from the environment.
func TestUnwritableFileIsOnlyNoted(t *testing.T) {
	t.Setenv("VIY_SERVER", "a:1")
	t.Setenv("VIY_TOKEN", "abc")
	c, notes, err := Open(filepath.Join(t.TempDir(), "no", "such", "agent.yaml"))
	if err != nil || c.Server != "a:1" || len(notes) != 1 {
		t.Fatal(c, notes, err)
	}
}

func TestSaveKeepsEverything(t *testing.T) {
	c, err := load(t, base+"interval: 90s\nhost:\n  enabled: false\nchecks:\n  enabled: false\ndocker:\n  enabled: true\n  exclude: [db, cache]\n")
	if err != nil {
		t.Fatal(err)
	}
	if err := Save(c); err != nil {
		t.Fatal(err)
	}
	again, err := Load(c.Path)
	if err != nil || !reflect.DeepEqual(c, again) {
		t.Fatalf("%+v\n%+v\n%v", c, again, err)
	}
}

func TestUnfilledEnvironmentNamesTheVariable(t *testing.T) {
	t.Setenv("VIY_SERVER", "a:1")
	t.Setenv("VIY_TOKEN", "")
	_, err := Load(filepath.Join(t.TempDir(), "absent.yaml"))
	if err == nil || !strings.Contains(err.Error(), "VIY_TOKEN") {
		t.Fatalf("err %v", err)
	}
}

// The earlier guide had owners mount a file that only forbids checks.
func TestEnvironmentFillsWhatTheFileLacks(t *testing.T) {
	t.Setenv("VIY_SERVER", "env.example.com:9443")
	t.Setenv("VIY_TOKEN", "from-env")
	t.Setenv("VIY_FINGERPRINT", "sha256:env")
	path := filepath.Join(t.TempDir(), "agent.yaml")
	const text = "checks:\n  enabled: false\n"
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	c, notes, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if c.Server != "env.example.com:9443" || c.Token != "from-env" || c.Fingerprint != "sha256:env" || c.Checks.Enabled || len(notes) != 0 {
		t.Fatalf("got %+v %v", c, notes)
	}
	if data, _ := os.ReadFile(path); string(data) != text {
		t.Fatalf("the owner's file was rewritten: %s", data)
	}
	// A file naming its own server never takes a fingerprint meant for another.
	own, err := load(t, base)
	if err != nil || own.Server != "localhost:9443" || own.Token != "abc" || own.Fingerprint != "" {
		t.Fatal(own, err)
	}
}
