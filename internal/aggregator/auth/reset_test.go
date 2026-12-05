package auth

import (
	"testing"
	"time"
)

func (e *env) ask(t *testing.T, a *Auth, from, address string) string {
	t.Helper()
	token, err := a.StartReset(ctx, from, address)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func TestResetChangesThePasswordOnce(t *testing.T) {
	e := newEnv(t)
	a, session := e.registered(t)
	if e.ask(t, a, client, "someone@example.com") != "" {
		t.Fatal("a stranger got a token")
	}
	token := e.ask(t, a, client, "OWNER@example.com")
	if token == "" {
		t.Fatal("no token")
	}
	e.reopen(t) // the link survives a restart
	a = e.auth(t)
	want(t, a.FinishReset(ctx, client, "wrong", "new-password"), ErrBadReset)
	want(t, a.FinishReset(ctx, client, token, "short"), ErrPasswordLength)
	want(t, a.FinishReset(ctx, client, token, "new-password"), nil)
	if a.Valid(ctx, session) {
		t.Fatal("old sessions survive")
	}
	_, err := a.Login(ctx, client, email, password)
	want(t, err, ErrWrongCredentials)
	_, err = a.Login(ctx, client, email, "new-password")
	want(t, err, nil)
	want(t, a.FinishReset(ctx, client, token, "another-password"), ErrBadReset)
}

func TestResetExpires(t *testing.T) {
	e := newEnv(t)
	a, _ := e.registered(t)
	token := e.ask(t, a, client, email)
	e.now = e.now.Add(30 * time.Minute)
	want(t, a.FinishReset(ctx, client, token, "new-password"), ErrBadReset)
}

func TestResetIsRateLimited(t *testing.T) {
	e := newEnv(t)
	a, _ := e.registered(t)
	first := e.ask(t, a, client, email)
	// A second letter is not sent at once, and the first link keeps working.
	if e.ask(t, a, "100.64.0.8", email) != "" {
		t.Fatal("second token at once")
	}
	e.ask(t, a, client, email)
	e.ask(t, a, client, email)
	_, err := a.StartReset(ctx, client, email)
	want(t, err, ErrThrottled)
	want(t, a.FinishReset(ctx, "100.64.0.9", first, "new-password"), nil)
	// Guessing locks the guesser out.
	for range maxFailures {
		want(t, a.FinishReset(ctx, "100.64.0.9", "guess", "new-password"), ErrBadReset)
	}
	want(t, a.FinishReset(ctx, "100.64.0.9", "guess", "new-password"), ErrThrottled)
	e.now = e.now.Add(time.Hour)
	if e.ask(t, a, client, email) == "" {
		t.Fatal("no token an hour later")
	}
}

func TestResetAdminDropsTheLink(t *testing.T) {
	e := newEnv(t)
	a, _ := e.registered(t)
	token := e.ask(t, a, client, email)
	if err := Reset(ctx, e.db); err != nil {
		t.Fatal(err)
	}
	a = e.auth(t)
	want(t, a.FinishReset(ctx, client, token, "new-password"), ErrBadReset)
}
