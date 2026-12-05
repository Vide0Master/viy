package db

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var ctx = context.Background()

func open(t *testing.T, path string) *DB {
	t.Helper()
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}

func temp(t *testing.T) *DB { return open(t, filepath.Join(t.TempDir(), "sub", "viy.db")) }

func create(t *testing.T, d *DB, name string) string {
	t.Helper()
	token, err := d.CreateAgent(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func lookup(t *testing.T, d *DB, token string) (string, bool) {
	t.Helper()
	name, ok, err := d.LookupToken(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	return name, ok
}

func TestCreateAndLookup(t *testing.T) {
	d := temp(t)
	b, a := create(t, d, "b"), create(t, d, "a")
	if a == b || !strings.HasPrefix(a, "viy_") || len(a) != 4+43 {
		t.Fatalf("tokens %q %q", a, b)
	}
	if name, ok := lookup(t, d, a); !ok || name != "a" {
		t.Fatal(name, ok)
	}
	if _, ok := lookup(t, d, "viy_nope"); ok {
		t.Fatal("unknown token accepted")
	}
	if names, err := d.Agents(ctx); err != nil || !slices.Equal(names, []string{"a", "b"}) {
		t.Fatal(names, err)
	}
}

func TestTokenNotStoredInClear(t *testing.T) {
	dir := t.TempDir()
	d := open(t, filepath.Join(dir, "viy.db"))
	token := create(t, d, "a")
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	files, _ := os.ReadDir(dir)
	for _, f := range files {
		data, err := os.ReadFile(filepath.Join(dir, f.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(data, []byte(token)) || bytes.Contains(data, []byte(token[4:])) {
			t.Fatalf("token found in %s", f.Name())
		}
	}
}

func TestBadNames(t *testing.T) {
	d := temp(t)
	for _, name := range []string{"", "a b", "a/b", strings.Repeat("a", 65)} {
		if _, err := d.CreateAgent(ctx, name); !errors.Is(err, ErrBadName) {
			t.Errorf("%q: %v", name, err)
		}
	}
	create(t, d, strings.Repeat("a", 64))
}

// "." and ".." would be rewritten away in a URL path, leaving an agent nobody can revoke.
func TestDotNames(t *testing.T) {
	d := temp(t)
	for _, name := range []string{".", ".."} {
		if _, err := d.CreateAgent(ctx, name); !errors.Is(err, ErrBadName) {
			t.Errorf("%q: %v", name, err)
		}
	}
}

func TestDuplicateNameIgnoresCase(t *testing.T) {
	d := temp(t)
	create(t, d, "Server")
	if _, err := d.CreateAgent(ctx, "server"); !errors.Is(err, ErrExists) {
		t.Fatal(err)
	}
}

func TestDeletedTokenStaysDeadAfterRecreate(t *testing.T) {
	d := temp(t)
	old := create(t, d, "a")
	if err := d.DeleteAgent(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	create(t, d, "a")
	if _, ok := lookup(t, d, old); ok {
		t.Fatal("old token works")
	}
}

func TestSurvivesReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "viy.db")
	d := open(t, path)
	token := create(t, d, "a")
	_ = d.Close()
	if name, ok := lookup(t, open(t, path), token); !ok || name != "a" {
		t.Fatal(name, ok)
	}
}

func TestUnknownDelete(t *testing.T) {
	if err := temp(t).DeleteAgent(ctx, "a"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}

func TestUpdateChecks(t *testing.T) {
	ctx := context.Background()
	d := temp(t)
	expect := func(want bool) {
		t.Helper()
		if on, err := d.UpdateChecks(ctx); err != nil || on != want {
			t.Fatal(on, err, want)
		}
	}
	expect(true)
	for _, on := range []bool{false, true} {
		if err := d.SetUpdateChecks(ctx, on); err != nil {
			t.Fatal(err)
		}
		expect(on)
	}
}
