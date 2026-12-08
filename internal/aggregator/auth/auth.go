// Package auth guards the admin panel: one admin, registered with a setup secret.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/mail"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/Vide0Master/viy/internal/aggregator/db"
)

const (
	SessionTTL  = 7 * 24 * time.Hour
	maxFailures = 5
	lockout     = time.Minute
	failureAge  = time.Hour // after which failed attempts are forgotten
)

var (
	ErrWrongSecret      = errors.New("wrong setup secret")
	ErrWrongCredentials = errors.New("wrong email or password")
	ErrBadEmail         = errors.New("not an email address")
	ErrPasswordLength   = errors.New("password must be 10 to 72 bytes")
	ErrAlreadySetUp     = errors.New("the admin is already registered")
	ErrNotSetUp         = errors.New("no admin is registered yet")
	ErrThrottled        = errors.New("too many attempts, wait a minute")
)

type Auth struct {
	db   *db.DB
	now  func() time.Time
	path string

	// mu also serialises attempts, so parallel guesses cannot outrun the counters.
	mu       sync.Mutex
	secret   string
	attempts map[string]attempts
	asks     map[string][]time.Time // password reset requests
}

type attempts struct {
	failures    int
	lockedUntil time.Time
	last        time.Time
}

// New issues a fresh setup secret on every start until an admin exists.
func New(d *db.DB, dataDir string, now func() time.Time) (*Auth, error) {
	a := &Auth{db: d, now: now, path: filepath.Join(dataDir, "setup-secret"), attempts: map[string]attempts{}, asks: map[string][]time.Time{}}
	_, _, exists, err := a.admin(context.Background())
	if err != nil {
		return nil, err
	}
	if err := os.Remove(a.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if exists {
		return a, nil
	}
	if a.secret, err = random(); err != nil {
		return nil, err
	}
	if err := os.WriteFile(a.path, []byte(a.secret+"\n"), 0o600); err != nil {
		return nil, fmt.Errorf("write setup secret: %w", err)
	}
	return a, nil
}

func (a *Auth) SetupSecret() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.secret
}

func (a *Auth) SecretPath() string { return a.path }

// Setup registers the admin and logs them in. It is not throttled: the secret cannot
// be guessed, and a lockout would let anyone delay the registration.
func (a *Auth) Setup(ctx context.Context, secret, email, password string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.secret == "" {
		return "", ErrAlreadySetUp
	}
	if subtle.ConstantTimeCompare([]byte(secret), []byte(a.secret)) != 1 {
		return "", ErrWrongSecret
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || len(email) > 254 {
		return "", ErrBadEmail
	}
	if len(password) < 10 || len(password) > 72 {
		return "", ErrPasswordLength
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	tx, err := a.db.SQL.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES ('admin_email', ?), ('admin_password', ?)`,
		[]byte(strings.ToLower(email)), hash); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	a.secret = ""
	// A leftover file is harmless now and is removed on the next start.
	_ = os.Remove(a.path)
	return a.newSession(ctx)
}

// Login throttles by client address, so one guesser cannot lock everybody out.
func (a *Auth) Login(ctx context.Context, client, email, password string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.now().Before(a.attempts[client].lockedUntil) {
		return "", ErrThrottled
	}
	wantEmail, hash, exists, err := a.admin(ctx)
	if err != nil {
		return "", err
	}
	if !exists {
		return "", ErrNotSetUp
	}
	// The hash is always checked, so timing does not tell whether the email exists.
	passwordOK := bcrypt.CompareHashAndPassword(hash, []byte(password)) == nil
	if !passwordOK || strings.ToLower(email) != wantEmail {
		a.fail(client)
		return "", ErrWrongCredentials
	}
	delete(a.attempts, client)
	return a.newSession(ctx)
}

func (a *Auth) Valid(ctx context.Context, session string) bool {
	var n int
	err := a.db.SQL.QueryRowContext(ctx, `SELECT count(*) FROM sessions WHERE hash = ? AND expires_at > ?`,
		hash(session), a.now().Unix()).Scan(&n)
	return err == nil && n == 1
}

func (a *Auth) Logout(ctx context.Context, session string) error {
	_, err := a.db.SQL.ExecContext(ctx, `DELETE FROM sessions WHERE hash = ?`, hash(session))
	return err
}

// Tidy forgets expired sessions and reset links, and clients not heard from.
func (a *Auth) Tidy(ctx context.Context) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	maps.DeleteFunc(a.attempts, func(_ string, c attempts) bool { return now.Sub(c.last) >= failureAge })
	maps.DeleteFunc(a.asks, func(_ string, at []time.Time) bool {
		return !slices.ContainsFunc(at, func(t time.Time) bool { return now.Sub(t) < askWindow })
	})
	if _, err := a.db.SQL.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, now.Unix()); err != nil {
		return err
	}
	link, err := a.reset(ctx)
	if err != nil || link.Hash == nil || now.Sub(time.Unix(link.Issued, 0)) < ResetTTL {
		return err
	}
	_, err = a.db.SQL.ExecContext(ctx, `DELETE FROM settings WHERE key = 'reset'`)
	return err
}

// Reset removes the admin and every session; agents stay.
func Reset(ctx context.Context, d *db.DB) error {
	_, err := d.SQL.ExecContext(ctx, `DELETE FROM sessions; DELETE FROM settings WHERE key IN ('admin_email', 'admin_password', 'reset')`)
	return err
}

func (a *Auth) admin(ctx context.Context) (email string, passwordHash []byte, exists bool, err error) {
	var e []byte
	err = a.db.SQL.QueryRowContext(ctx, `SELECT e.value, p.value FROM settings e, settings p
		WHERE e.key = 'admin_email' AND p.key = 'admin_password'`).Scan(&e, &passwordHash)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, false, nil
	}
	return string(e), passwordHash, err == nil, err
}

func (a *Auth) fail(client string) {
	c := a.attempts[client]
	if c.failures++; c.failures >= maxFailures {
		c = attempts{lockedUntil: a.now().Add(lockout)}
	}
	c.last = a.now()
	a.attempts[client] = c
}

func (a *Auth) newSession(ctx context.Context) (string, error) {
	session, err := random()
	if err != nil {
		return "", err
	}
	if _, err := a.db.SQL.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, a.now().Unix()); err != nil {
		return "", err
	}
	_, err = a.db.SQL.ExecContext(ctx, `INSERT INTO sessions (hash, expires_at) VALUES (?, ?)`,
		hash(session), a.now().Add(SessionTTL).Unix())
	return session, err
}

func random() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func hash(s string) []byte {
	sum := sha256.Sum256([]byte(s))
	return sum[:]
}
