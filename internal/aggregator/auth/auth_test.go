package auth

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Vide0Master/viy/internal/aggregator/db"
)

var ctx = context.Background()

const email, password = "owner@example.com", "correct-horse"

const client = "100.64.0.7"

type env struct {
	dir string
	db  *db.DB
	now time.Time
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{dir: t.TempDir(), now: time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)}
	e.reopen(t)
	return e
}

func (e *env) reopen(t *testing.T) {
	t.Helper()
	if e.db != nil {
		_ = e.db.Close()
	}
	d, err := db.Open(filepath.Join(e.dir, "viy.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	e.db = d
}

func (e *env) auth(t *testing.T) *Auth {
	t.Helper()
	a, err := New(e.db, e.dir, func() time.Time { return e.now })
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func (e *env) registered(t *testing.T) (*Auth, string) {
	t.Helper()
	a := e.auth(t)
	s, err := a.Setup(ctx, a.SetupSecret(), email, password)
	if err != nil {
		t.Fatal(err)
	}
	return a, s
}

func (e *env) secretFile(t *testing.T) (string, bool) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(e.dir, "setup-secret"))
	if os.IsNotExist(err) {
		return "", false
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(data)), true
}

func want(t *testing.T, got, target error) {
	t.Helper()
	if !errors.Is(got, target) {
		t.Fatalf("error %v, want %v", got, target)
	}
}

func TestSecretFileCreated(t *testing.T) {
	e := newEnv(t)
	a := e.auth(t)
	file, ok := e.secretFile(t)
	if !ok || len(file) < 32 || file != a.SetupSecret() || a.SecretPath() != filepath.Join(e.dir, "setup-secret") {
		t.Fatalf("%q %q %v", file, a.SetupSecret(), ok)
	}
}

func TestEveryStartWithoutAdminNewSecret(t *testing.T) {
	e := newEnv(t)
	old := e.auth(t).SetupSecret()
	a := e.auth(t)
	if file, _ := e.secretFile(t); file == old || file != a.SetupSecret() {
		t.Fatal("secret not replaced")
	}
	_, err := a.Setup(ctx, old, email, password)
	want(t, err, ErrWrongSecret)
}

func TestSetupDeletesFile(t *testing.T) {
	e := newEnv(t)
	a, s := e.registered(t)
	if _, ok := e.secretFile(t); ok || a.SetupSecret() != "" || !a.Valid(ctx, s) {
		t.Fatal("setup incomplete")
	}
}

func TestNoSecretAfterSetupOnRestart(t *testing.T) {
	e := newEnv(t)
	e.registered(t)
	if err := os.WriteFile(filepath.Join(e.dir, "setup-secret"), []byte("stale"), 0o600); err != nil {
		t.Fatal(err)
	}
	if a := e.auth(t); a.SetupSecret() != "" {
		t.Fatal("secret issued")
	}
	if _, ok := e.secretFile(t); ok {
		t.Fatal("stale file left")
	}
}

func TestSetupNeedsSecret(t *testing.T) {
	a := newEnv(t).auth(t)
	for _, secret := range []string{"", "nope"} {
		_, err := a.Setup(ctx, secret, email, password)
		want(t, err, ErrWrongSecret)
	}
	_, err := a.Login(ctx, client, email, password)
	want(t, err, ErrNotSetUp)
}

func TestSetupOnlyOnce(t *testing.T) {
	e := newEnv(t)
	a := e.auth(t)
	secret := a.SetupSecret()
	if _, err := a.Setup(ctx, secret, email, password); err != nil {
		t.Fatal(err)
	}
	_, err := a.Setup(ctx, secret, "other@example.com", password)
	want(t, err, ErrAlreadySetUp)
}

func TestBadEmail(t *testing.T) {
	a := newEnv(t).auth(t)
	for _, bad := range []string{"", "a", "A <a@b.c>", strings.Repeat("a", 250) + "@b.cd"} {
		_, err := a.Setup(ctx, a.SetupSecret(), bad, password)
		want(t, err, ErrBadEmail)
	}
}

func TestPasswordLength(t *testing.T) {
	a := newEnv(t).auth(t)
	for _, n := range []int{9, 73} {
		_, err := a.Setup(ctx, a.SetupSecret(), email, strings.Repeat("p", n))
		want(t, err, ErrPasswordLength)
	}
	if _, err := a.Setup(ctx, a.SetupSecret(), email, strings.Repeat("p", 10)); err != nil {
		t.Fatal(err)
	}
}

func TestLoginEmailIgnoresCase(t *testing.T) {
	a, _ := newEnv(t).registered(t)
	s, err := a.Login(ctx, client, "Owner@Example.COM", password)
	if err != nil || !a.Valid(ctx, s) {
		t.Fatal(err)
	}
}

func TestWrongEmailAndPasswordLookAlike(t *testing.T) {
	a, _ := newEnv(t).registered(t)
	_, e1 := a.Login(ctx, client, "other@example.com", password)
	_, e2 := a.Login(ctx, client, email, "wrong-password")
	want(t, e1, ErrWrongCredentials)
	want(t, e2, ErrWrongCredentials)
}

func TestLogout(t *testing.T) {
	a, s := newEnv(t).registered(t)
	if err := a.Logout(ctx, s); err != nil || a.Valid(ctx, s) || a.Valid(ctx, "") {
		t.Fatal("still valid", err)
	}
}

func TestSessionExpires(t *testing.T) {
	e := newEnv(t)
	a, s := e.registered(t)
	e.now = e.now.Add(7*24*time.Hour - time.Second)
	if !a.Valid(ctx, s) {
		t.Fatal("expired early")
	}
	e.now = e.now.Add(time.Second)
	if a.Valid(ctx, s) {
		t.Fatal("still valid")
	}
}

func TestThrottle(t *testing.T) {
	e := newEnv(t)
	a, _ := e.registered(t)
	for range 5 {
		_, err := a.Login(ctx, client, email, "wrong-password")
		want(t, err, ErrWrongCredentials)
	}
	_, err := a.Login(ctx, client, email, password)
	want(t, err, ErrThrottled)
	e.now = e.now.Add(61 * time.Second)
	if _, err := a.Login(ctx, client, email, password); err != nil {
		t.Fatal(err)
	}
}

// Someone else guessing must not keep the admin out of their own panel.
func TestThrottleIsPerClient(t *testing.T) {
	a, _ := newEnv(t).registered(t)
	for range 6 {
		_, _ = a.Login(ctx, "100.64.0.9", email, "wrong-password")
	}
	_, err := a.Login(ctx, "100.64.0.9", email, password)
	want(t, err, ErrThrottled)
	if _, err := a.Login(ctx, client, email, password); err != nil {
		t.Fatal(err)
	}
}

// The setup secret cannot be guessed, so wrong ones must not block the right one.
func TestSetupNotThrottled(t *testing.T) {
	a := newEnv(t).auth(t)
	for range 20 {
		_, err := a.Setup(ctx, "no", email, password)
		want(t, err, ErrWrongSecret)
	}
	if _, err := a.Setup(ctx, a.SetupSecret(), email, password); err != nil {
		t.Fatal(err)
	}
}

func TestSurvivesReopen(t *testing.T) {
	e := newEnv(t)
	_, s := e.registered(t)
	e.reopen(t)
	a := e.auth(t)
	if !a.Valid(ctx, s) {
		t.Fatal("session lost")
	}
	if _, err := a.Login(ctx, client, email, password); err != nil {
		t.Fatal(err)
	}
}

func TestResetKeepsAgents(t *testing.T) {
	e := newEnv(t)
	_, s := e.registered(t)
	if _, err := e.db.CreateAgent(ctx, "box"); err != nil {
		t.Fatal(err)
	}
	if err := Reset(ctx, e.db); err != nil {
		t.Fatal(err)
	}
	a := e.auth(t)
	if a.Valid(ctx, s) || a.SetupSecret() == "" {
		t.Fatal("admin not reset")
	}
	if names, _ := e.db.Agents(ctx); len(names) != 1 {
		t.Fatal(names)
	}
}
