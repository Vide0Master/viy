package db

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"net/netip"
	"regexp"
	"strings"
)

var (
	ErrBadName  = errors.New("agent name must be 1-64 letters, digits, dots, dashes or underscores")
	ErrExists   = errors.New("an agent with this name exists")
	ErrNotFound = errors.New("not found")
)

var nameRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// The token is random and long, so a plain hash is enough to store it.
func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// CreateAgent adds an agent and returns its token, which is not stored.
func (d *DB) CreateAgent(ctx context.Context, name string) (string, error) {
	if !nameRe.MatchString(name) || name == "." || name == ".." {
		return "", ErrBadName
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	token := "viy_" + base64.RawURLEncoding.EncodeToString(raw)
	res, err := d.SQL.ExecContext(ctx,
		`INSERT INTO agents (name, token_hash, created_at) VALUES (?, ?, unixepoch()) ON CONFLICT(name) DO NOTHING`,
		name, hashToken(token))
	if err != nil {
		return "", err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return "", errors.Join(ErrExists, err)
	}
	return token, nil
}

// DeleteAgent also takes the agent off its checks, so a new agent with the same
// name does not inherit them.
func (d *DB) DeleteAgent(ctx context.Context, name string) error {
	return d.tx(ctx, func(tx *sql.Tx) error {
		if err := affected(tx.ExecContext(ctx, `DELETE FROM agents WHERE name = ? COLLATE BINARY`, name)); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM history_hours WHERE substr(series, 1, ?) = ?`,
			len(AgentSeries(name, "")), AgentSeries(name, "")); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE checks SET agent = '', revision = revision + 1 WHERE agent = ?`, name)
		return err
	})
}

// RenameAgent gives an agent another name, and everything that goes by the old one follows:
// its settings, its checks (which are restarted, as they are told a new agent) and its history.
// The key stays the same.
func (d *DB) RenameAgent(ctx context.Context, old, name string) error {
	if !nameRe.MatchString(name) || name == "." || name == ".." {
		return ErrBadName
	}
	return d.tx(ctx, func(tx *sql.Tx) error {
		var taken int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM agents WHERE name = ? COLLATE NOCASE AND name != ? COLLATE BINARY`, name, old).Scan(&taken); err != nil {
			return err
		}
		if taken > 0 {
			return ErrExists
		}
		// agent_settings points at the name; both change before the check.
		if _, err := tx.ExecContext(ctx, `PRAGMA defer_foreign_keys = ON`); err != nil {
			return err
		}
		if err := affected(tx.ExecContext(ctx, `UPDATE agents SET name = ? WHERE name = ? COLLATE BINARY`, name, old)); err != nil {
			return err
		}
		if old == name {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE agent_settings SET agent = ? WHERE agent = ? COLLATE BINARY`, name, old); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE checks SET agent = ?, revision = revision + 1 WHERE agent = ?`, name, old); err != nil {
			return err
		}
		from, to := AgentSeries(old, ""), AgentSeries(name, "")
		_, err := tx.ExecContext(ctx, `UPDATE history_hours SET series = ? || substr(series, ?) WHERE substr(series, 1, ?) = ?`, to, len(from)+1, len(from), from)
		return err
	})
}

func (d *DB) LookupToken(ctx context.Context, token string) (string, bool, error) {
	var name string
	err := d.SQL.QueryRowContext(ctx, `SELECT name FROM agents WHERE token_hash = ?`, hashToken(token)).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return name, err == nil, err
}

// Agents returns all agent names, sorted.
func (d *DB) Agents(ctx context.Context) ([]string, error) {
	rows, err := d.SQL.QueryContext(ctx, `SELECT name FROM agents ORDER BY name COLLATE BINARY`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		names = append(names, n)
	}
	return names, rows.Err()
}

// AgentAddress is the one address an agent's key is bound to; "" is any.
func (d *DB) AgentAddress(ctx context.Context, name string) (string, error) {
	var address string
	err := d.SQL.QueryRowContext(ctx, `SELECT address FROM agents WHERE name = ? COLLATE BINARY`, name).Scan(&address)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return address, err
}

// SetAgentAddress binds an agent's key to an address; "" releases it.
func (d *DB) SetAgentAddress(ctx context.Context, name, address string) error {
	if address = strings.TrimSpace(address); address != "" {
		a, err := netip.ParseAddr(address)
		if err != nil || a.Zone() != "" {
			return Invalid{"address"}
		}
		address = a.Unmap().String()
	}
	return affected(d.SQL.ExecContext(ctx, `UPDATE agents SET address = ? WHERE name = ? COLLATE BINARY`, address, name))
}
