package db

import (
	"context"
	"database/sql"
)

// Push is the setting of browser notifications. The keys are made once: browsers
// subscribe to the public one, so new keys would orphan every subscription.
type Push struct {
	Enabled bool   `json:"enabled"`
	Public  string `json:"public"`
	Private string `json:"private"`
}

func (d *DB) Push(ctx context.Context) (Push, error) {
	var p Push
	err := d.setting(ctx, "push", &p)
	return p, err
}

// SavePush stores the setting; switching it off forgets every browser.
func (d *DB) SavePush(ctx context.Context, p Push) error {
	if !p.Enabled {
		if _, err := d.SQL.ExecContext(ctx, `DELETE FROM subscribers WHERE push != ''`); err != nil {
			return err
		}
	}
	return d.saveSetting(ctx, "push", p)
}

// SubscribePush stores a browser following an event; s.Email is its endpoint.
// It asked the visitor itself, so there is nothing to confirm.
func (d *DB) SubscribePush(ctx context.Context, s Subscriber, now int64) error {
	told, err := toJSON(s.Told)
	if err != nil {
		return err
	}
	return d.tx(ctx, func(tx *sql.Tx) error {
		var followers, same int
		if err := tx.QueryRowContext(ctx, `SELECT count(*), count(CASE WHEN email = ? THEN 1 END) FROM subscribers WHERE kind = ? AND event = ?`,
			s.Email, s.Kind, s.Event).Scan(&followers, &same); err != nil || same == 0 && followers >= MaxFollowers {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO subscribers (kind, event, email, push, language, token, confirmed, created_at, asked_at, told)
			VALUES (?, ?, ?, ?, ?, ?, 1, ?, ?, ?)
			ON CONFLICT (kind, event, email) DO UPDATE SET push = excluded.push, language = excluded.language`,
			s.Kind, s.Event, s.Email, s.Push, s.Language, s.Token, now, now, told)
		return err
	})
}

// Following lists what a browser follows, as "incident-1" or "maintenance-1".
func (d *DB) Following(ctx context.Context, endpoint string) ([]string, error) {
	found, err := d.subscribers(ctx, `WHERE email = ? AND push != ''`, endpoint)
	out := []string{}
	for _, s := range found {
		out = append(out, s.Key())
	}
	return out, err
}

// UnsubscribePush forgets a browser: one event, or with an empty kind all.
func (d *DB) UnsubscribePush(ctx context.Context, endpoint, kind string, event int64) error {
	_, err := d.SQL.ExecContext(ctx, `DELETE FROM subscribers WHERE email = ? AND push != '' AND (? = '' OR kind = ? AND event = ?)`,
		endpoint, kind, kind, event)
	return err
}
