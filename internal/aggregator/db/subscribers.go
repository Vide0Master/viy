package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

const (
	// MaxFollowers bounds one event; further askers are quietly not written to.
	MaxFollowers = 200
	// A subscription nobody confirms is forgotten after this.
	unconfirmedFor = 24 * time.Hour
	// Within askPause one address is asked once about one event, and about no
	// more than maxAsked events.
	askPause = 10 * time.Minute
	maxAsked = 3
)

// Told is what a follower has heard of the event.
type Told struct {
	Update    int64   `json:"update,omitempty"` // the last incident update
	Title     string  `json:"title"`
	Started   bool    `json:"started,omitempty"`
	Start     int64   `json:"start,omitempty"`
	Deadlines []int64 `json:"deadlines,omitempty"`
	Message   string  `json:"message,omitempty"`
}

// Subscriber follows one incident or maintenance.
type Subscriber struct {
	ID        int64
	Kind      string // "incident" or "maintenance"
	Event     int64
	Email     string
	Language  string
	Token     string // confirms, and later takes the subscription away
	Confirmed bool
	Told      Told
	Tries     int
	// Push holds the keys of a browser, whose endpoint stands in Email; "" is mail.
	Push string
}

// Key names the event followed.
func (s Subscriber) Key() string { return fmt.Sprintf("%s-%d", s.Kind, s.Event) }

// Subscribe stores an unconfirmed follower and reports whether a letter asking
// to confirm is to be sent. The caller answers the same either way.
func (d *DB) Subscribe(ctx context.Context, s *Subscriber, now time.Time) (send bool, err error) {
	told, err := toJSON(s.Told)
	if err != nil {
		return false, err
	}
	err = d.tx(ctx, func(tx *sql.Tx) error {
		var recent, same, followers int
		if err := tx.QueryRowContext(ctx, `SELECT count(*), count(CASE WHEN kind = ? AND event = ? THEN 1 END)
			FROM subscribers WHERE email = ? AND asked_at > ?`,
			s.Kind, s.Event, s.Email, now.Add(-askPause).Unix()).Scan(&recent, &same); err != nil || same > 0 || recent >= maxAsked {
			return err
		}
		var id int64
		var token string
		var confirmed bool
		err := tx.QueryRowContext(ctx, `SELECT id, token, confirmed FROM subscribers WHERE kind = ? AND event = ? AND email = ?`,
			s.Kind, s.Event, s.Email).Scan(&id, &token, &confirmed)
		switch {
		case err == nil && confirmed:
			return nil
		case err == nil:
			s.ID, s.Token, send = id, token, true
			_, err = tx.ExecContext(ctx, `UPDATE subscribers SET asked_at = ?, language = ? WHERE id = ?`, now.Unix(), s.Language, id)
			return err
		case !errors.Is(err, sql.ErrNoRows):
			return err
		}
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM subscribers WHERE kind = ? AND event = ?`, s.Kind, s.Event).Scan(&followers); err != nil || followers >= MaxFollowers {
			return err
		}
		send = true
		_, err = tx.ExecContext(ctx, `INSERT INTO subscribers (kind, event, email, language, token, created_at, asked_at, told)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, s.Kind, s.Event, s.Email, s.Language, s.Token, now.Unix(), now.Unix(), told)
		return err
	})
	return send, err
}

func (d *DB) subscribers(ctx context.Context, where string, args ...any) ([]Subscriber, error) {
	var out []Subscriber
	err := each(ctx, d.SQL, func(r *sql.Rows) error {
		var s Subscriber
		var told string
		if err := r.Scan(&s.ID, &s.Kind, &s.Event, &s.Email, &s.Language, &s.Token, &s.Confirmed, &told, &s.Tries, &s.Push); err != nil {
			return err
		}
		err := fromJSON(told, &s.Told)
		out = append(out, s)
		return err
	}, `SELECT id, kind, event, email, language, token, confirmed, told, tries, push FROM subscribers `+where, args...)
	return out, err
}

// Due lists the followers who may be written to now.
func (d *DB) Due(ctx context.Context, now time.Time) ([]Subscriber, error) {
	if _, err := d.SQL.ExecContext(ctx, `DELETE FROM subscribers WHERE confirmed = 0 AND created_at <= ?`, now.Add(-unconfirmedFor).Unix()); err != nil {
		return nil, err
	}
	return d.subscribers(ctx, `WHERE retry_at <= ? ORDER BY id`, now.Unix())
}

// Confirm and Unsubscribe act on the token of a letter and return whose it was.
func (d *DB) Confirm(ctx context.Context, token string) (Subscriber, error) {
	return d.byToken(ctx, token, `UPDATE subscribers SET confirmed = 1 WHERE token = ?`)
}

func (d *DB) Unsubscribe(ctx context.Context, token string) (Subscriber, error) {
	return d.byToken(ctx, token, `DELETE FROM subscribers WHERE token = ?`)
}

func (d *DB) byToken(ctx context.Context, token, change string) (Subscriber, error) {
	found, err := d.subscribers(ctx, `WHERE token = ?`, token)
	if err != nil {
		return Subscriber{}, err
	}
	if len(found) == 0 {
		return Subscriber{}, ErrNotFound
	}
	_, err = d.SQL.ExecContext(ctx, change, token)
	return found[0], err
}

// Heard records what a follower has now been told.
func (d *DB) Heard(ctx context.Context, id int64, told Told) error {
	text, err := toJSON(told)
	if err != nil {
		return err
	}
	_, err = d.SQL.ExecContext(ctx, `UPDATE subscribers SET told = ?, tries = 0, retry_at = 0 WHERE id = ?`, text, id)
	return err
}

// Retry puts a follower aside after a letter failed to leave.
func (d *DB) Retry(ctx context.Context, id int64, at time.Time) error {
	_, err := d.SQL.ExecContext(ctx, `UPDATE subscribers SET tries = tries + 1, retry_at = ? WHERE id = ?`, at.Unix(), id)
	return err
}

func (d *DB) Forget(ctx context.Context, id int64) error {
	_, err := d.SQL.ExecContext(ctx, `DELETE FROM subscribers WHERE id = ?`, id)
	return err
}

func (d *DB) DropSubscribers(ctx context.Context) error {
	_, err := d.SQL.ExecContext(ctx, `DELETE FROM subscribers WHERE push = ''`)
	return err
}

// Followers counts the confirmed ones, keyed "incident-1" or "maintenance-1".
func (d *DB) Followers(ctx context.Context) (map[string]int, error) {
	out := map[string]int{}
	err := each(ctx, d.SQL, func(r *sql.Rows) error {
		var key string
		var n int
		err := r.Scan(&key, &n)
		out[key] = n
		return err
	}, `SELECT kind || '-' || event, count(*) FROM subscribers WHERE confirmed = 1 GROUP BY kind, event`)
	return out, err
}
