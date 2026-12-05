package config

import (
	"os"
	"path/filepath"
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
	t.Setenv("VIY_DOCKER", "true")
	if c, err = load(t, base); err != nil || !c.Docker.Enabled {
		t.Fatalf("got %+v, %v", c.Docker, err)
	}
	t.Setenv("VIY_DOCKER", "yes please")
	if _, err = load(t, base); err == nil || !strings.Contains(err.Error(), "VIY_DOCKER") {
		t.Fatal(err)
	}
}

func TestEnvironmentOverridesFile(t *testing.T) {
	t.Setenv("VIY_TOKEN", "fresh")
	t.Setenv("VIY_FINGERPRINT", "")
	c, err := load(t, base+"fingerprint: sha256:x\n")
	if err != nil || c.Token != "fresh" || c.Server != "localhost:9443" || c.Fingerprint != "sha256:x" {
		t.Fatalf("got %+v, %v", c, err)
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
