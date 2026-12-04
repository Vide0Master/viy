package host

import (
	"context"
	"testing"
	"time"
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
		if age := time.Since(time.UnixMilli(s.UnixMs)); age < 0 || age > 5*time.Second {
			t.Errorf("%s timestamp age %v", s.Name, age)
		}
	}
	for _, name := range []string{"host.cpu.percent", "host.mem.percent", "host.disk.percent"} {
		if !got[name] {
			t.Errorf("missing %s", name)
		}
	}
}
