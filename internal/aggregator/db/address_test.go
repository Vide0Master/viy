package db

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func TestAKeyIsBoundToAnAddress(t *testing.T) {
	ctx := context.Background()
	d, err := Open(filepath.Join(t.TempDir(), "viy.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if _, err := d.CreateAgent(ctx, "alpha"); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"example.com", "10.0.0.0/8", "fe80::1%eth0"} {
		if d.SetAgentAddress(ctx, "alpha", bad) == nil {
			t.Error(bad)
		}
	}
	if err := d.SetAgentAddress(ctx, "alpha", " ::ffff:10.0.0.7 "); err != nil {
		t.Fatal(err)
	}
	if got, err := d.AgentAddress(ctx, "alpha"); err != nil || got != "10.0.0.7" {
		t.Fatal(got, err)
	}
	if err := d.SetAgentAddress(ctx, "nobody", ""); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}
