package auth

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const (
	ResetTTL   = 30 * time.Minute
	resetPause = 2 * time.Minute // between two letters
	maxAsks    = 3               // by one client within askWindow
	askWindow  = 10 * time.Minute
)

var ErrBadReset = errors.New("this reset link is no longer valid")

type reset struct {
	Hash   []byte
	Issued int64
}

// Email is the administrator's address, "" before registration.
func (a *Auth) Email(ctx context.Context) (string, error) {
	email, _, _, err := a.admin(ctx)
	return email, err
}

// StartReset returns a one-time token to be mailed to email, or "" when there is
// nothing to send: the caller must answer the same either way.
func (a *Auth) StartReset(ctx context.Context, client, email string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	recent := slices.DeleteFunc(a.asks[client], func(at time.Time) bool { return now.Sub(at) >= askWindow })
	if len(recent) >= maxAsks {
		return "", ErrThrottled
	}
	a.asks[client] = append(recent, now)
	admin, _, exists, err := a.admin(ctx)
	if err != nil || !exists || strings.ToLower(strings.TrimSpace(email)) != admin {
		return "", err
	}
	last, err := a.reset(ctx)
	if err != nil || last.Hash != nil && now.Sub(time.Unix(last.Issued, 0)) < resetPause {
		return "", err
	}
	token, err := random()
	if err != nil {
		return "", err
	}
	value, err := json.Marshal(reset{hash(token), now.Unix()})
	if err != nil {
		return "", err
	}
	_, err = a.db.SQL.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES ('reset', ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, value)
	return token, err
}

// FinishReset sets a new password, ends every session and spends the token.
func (a *Auth) FinishReset(ctx context.Context, client, token, password string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.now().Before(a.attempts[client].lockedUntil) {
		return ErrThrottled
	}
	stored, err := a.reset(ctx)
	if err != nil {
		return err
	}
	if stored.Hash == nil || a.now().Sub(time.Unix(stored.Issued, 0)) >= ResetTTL ||
		subtle.ConstantTimeCompare(stored.Hash, hash(token)) != 1 {
		a.fail(client)
		return ErrBadReset
	}
	if len(password) < 10 || len(password) > 72 {
		return ErrPasswordLength
	}
	hashed, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	tx, err := a.db.SQL.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `UPDATE settings SET value = ? WHERE key = 'admin_password'`, hashed); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM settings WHERE key = 'reset'; DELETE FROM sessions`); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	delete(a.attempts, client)
	return nil
}

func (a *Auth) reset(ctx context.Context) (reset, error) {
	var out reset
	var value []byte
	err := a.db.SQL.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = 'reset'`).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	return out, json.Unmarshal(value, &out)
}
