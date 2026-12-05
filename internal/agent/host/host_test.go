package host

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	viyv1 "github.com/Vide0Master/viy/gen/viy/v1"
)

func TestCollect(t *testing.T) {
	samples, err := Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, s := range samples {
		got[s.Name] = true
		if s.Value < 0 || s.Value > 100 {
			t.Errorf("%s = %v", s.Name, s.Value)
		}
	}
	for _, name := range []string{"host.cpu.percent", "host.mem.percent", "host.disk.percent"} {
		if !got[name] {
			t.Errorf("missing %s", name)
		}
	}
}

func TestDiskPathFromEnvironment(t *testing.T) {
	t.Setenv("VIY_DISK_PATH", t.TempDir())
	samples, err := Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(samples, func(s *viyv1.Sample) bool { return s.Name == "host.disk.percent" }) {
		t.Fatal("no disk sample")
	}
}

func TestMissingDiskPathIsNamed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "absent")
	t.Setenv("VIY_DISK_PATH", path)
	if _, err := Collect(context.Background()); err == nil || !strings.Contains(err.Error(), path) {
		t.Fatalf("want an error naming %s, got %v", path, err)
	}
}
