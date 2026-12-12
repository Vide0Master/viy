package db

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
)

// Bucket sums up the results of one stretch of time. Failures are counted, not measured.
type Bucket struct {
	T             int64 // unix seconds at which the stretch begins
	Min, Max, Sum float64
	N, Fails      int
}

func (b *Bucket) Add(v float64, ok bool) {
	if !ok {
		b.Fails++
		return
	}
	b.Merge(Bucket{Min: v, Max: v, Sum: v, N: 1})
}

func (b *Bucket) Merge(o Bucket) {
	b.Fails += o.Fails
	if o.N == 0 {
		return
	}
	if b.N == 0 {
		b.Min, b.Max = o.Min, o.Max
	}
	b.Min, b.Max = min(b.Min, o.Min), max(b.Max, o.Max)
	b.Sum += o.Sum
	b.N += o.N
}

// CheckSeries names the response times of one check.
func CheckSeries(id int64) string { return "check/" + strconv.FormatInt(id, 10) }

// AgentSeries names one metric of an agent's server.
func AgentSeries(agent, metric string) string { return "agent/" + agent + "/" + metric }

// AddHours adds to the stored hours; each bucket carries only what is new.
func (d *DB) AddHours(ctx context.Context, add map[string]Bucket) error {
	return d.tx(ctx, func(tx *sql.Tx) error {
		for series, b := range add {
			if _, err := tx.ExecContext(ctx, `INSERT INTO history_hours (series, hour, min, max, sum, n, fails) VALUES (?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT(series, hour) DO UPDATE SET
					min = CASE WHEN n = 0 THEN excluded.min WHEN excluded.n = 0 THEN min ELSE min(min, excluded.min) END,
					max = CASE WHEN n = 0 THEN excluded.max WHEN excluded.n = 0 THEN max ELSE max(max, excluded.max) END,
					sum = sum + excluded.sum, n = n + excluded.n, fails = fails + excluded.fails`,
				series, b.T, b.Min, b.Max, b.Sum, b.N, b.Fails); err != nil {
				return err
			}
		}
		return nil
	})
}

// Hours returns the stored hours of a series from since on, oldest first.
func (d *DB) Hours(ctx context.Context, series string, since int64) ([]Bucket, error) {
	var out []Bucket
	err := each(ctx, d.SQL, func(r *sql.Rows) error {
		var b Bucket
		err := r.Scan(&b.T, &b.Min, &b.Max, &b.Sum, &b.N, &b.Fails)
		out = append(out, b)
		return err
	}, `SELECT hour, min, max, sum, n, fails FROM history_hours WHERE series = ? AND hour >= ? ORDER BY hour`, series, since)
	return out, err
}

// lastBefore picks, per service, the event in force just before a time.
const lastBefore = `SELECT (SELECT id FROM events WHERE service_id = s.id AND at < ?1 ORDER BY at DESC, id DESC LIMIT 1) AS id FROM services s`

// Prune forgets what is older than before: hours, events, the log of checks, resolved
// incidents and ended maintenance; and what belongs to checks that are gone.
func (d *DB) Prune(ctx context.Context, before int64) error {
	return d.tx(ctx, func(tx *sql.Tx) error {
		for _, query := range []string{
			`DELETE FROM history_hours WHERE hour < ?1
				OR series LIKE 'check/%' AND CAST(substr(series, 7) AS INTEGER) NOT IN (SELECT id FROM checks)`,
			`DELETE FROM check_log WHERE at < ?1 * 1000 OR check_id NOT IN (SELECT id FROM checks)`,
			// The event in force at the edge stays, or a quiet service would lose its status.
			`DELETE FROM events WHERE at < ?1 AND id NOT IN (SELECT id FROM (` + lastBefore + `) WHERE id IS NOT NULL)`,
			// An open incident stays however old it is: it is still being told.
			`DELETE FROM incidents WHERE id IN (SELECT incident_id FROM incident_updates
				WHERE id IN (SELECT max(id) FROM incident_updates GROUP BY incident_id) AND stage = 'resolved' AND at < ?1)`,
			`DELETE FROM maintenance WHERE ends_at > 0 AND ends_at < ?1`,
		} {
			if _, err := tx.ExecContext(ctx, query, before); err != nil {
				return err
			}
		}
		return nil
	})
}

// UnderMaintenance stands in an event, or in a page, where a status ID would.
const UnderMaintenance = -1

// Event is the moment a service began to show a status.
type Event struct {
	Service int64
	Status  int64  // 0 is no data, UnderMaintenance is announced work
	Effect  string // kept with the event, so a deleted status still counts; "" is no data
	At      int64  // unix seconds
	// Cause says why: "incident", "maintenance", "manual", or of a check "code",
	// "noanswer", "slow", "cert"; Detail is what visitors may read about it.
	Cause  string
	Detail string
}

// AddEvent records e; an event of a service deleted meanwhile is dropped.
func (d *DB) AddEvent(ctx context.Context, e Event) error {
	_, err := d.SQL.ExecContext(ctx, `INSERT INTO events (service_id, status, effect, at, cause, detail) SELECT id, ?, ?, ?, ?, ? FROM services WHERE id = ?`,
		e.Status, e.Effect, e.At, e.Cause, e.Detail, e.Service)
	return err
}

func (d *DB) events(ctx context.Context, where string, args ...any) (map[int64][]Event, error) {
	out := map[int64][]Event{}
	err := each(ctx, d.SQL, func(r *sql.Rows) error {
		var e Event
		err := r.Scan(&e.Service, &e.Status, &e.Effect, &e.At, &e.Cause, &e.Detail)
		out[e.Service] = append(out[e.Service], e)
		return err
	}, `SELECT service_id, status, effect, at, cause, detail FROM events WHERE `+where+` ORDER BY at, id`, args...)
	return out, err
}

// eventsSince goes service by service, so that the index on (service_id, at) serves both halves.
const eventsSince = `id IN (SELECT e.id FROM services s CROSS JOIN events e ON e.service_id = s.id AND e.at >= ?1
	UNION ALL ` + lastBefore + `)`

// Events returns per service the events from since on, preceded by the one in force at since.
func (d *DB) Events(ctx context.Context, since int64) (map[int64][]Event, error) {
	return d.events(ctx, eventsSince, since)
}

// LastEvents returns the newest event of every service that has one.
func (d *DB) LastEvents(ctx context.Context) (map[int64]Event, error) {
	all, err := d.events(ctx, `id IN (SELECT max(id) FROM events GROUP BY service_id)`)
	out := map[int64]Event{}
	for id, list := range all {
		out[id] = list[len(list)-1]
	}
	return out, err
}

// History is how long hours are kept and how many days the page draws.
type History struct {
	Days     int `json:"days"`
	PageDays int `json:"pageDays"`
}

const maxHistoryDays = 3650

func (d *DB) History(ctx context.Context) (History, error) {
	h := History{Days: 90, PageDays: 90}
	err := d.setting(ctx, "history", &h)
	return h, err
}

func (d *DB) SaveHistory(ctx context.Context, h History) error {
	if h.Days < 1 || h.Days > maxHistoryDays {
		return Invalid{"days"}
	}
	if h.PageDays != 30 && h.PageDays != 60 && h.PageDays != 90 {
		return Invalid{"pageDays"}
	}
	return d.saveSetting(ctx, "history", h)
}

// AgentPort is the port agents are told to connect to, where it differs from the
// one of the configured address, as behind a port forward; 0 is not set.
func (d *DB) AgentPort(ctx context.Context) (port int, err error) {
	err = d.setting(ctx, "agentPort", &port)
	return port, err
}

func (d *DB) SaveAgentPort(ctx context.Context, port int) error {
	if port < 0 || port > 65535 {
		return Invalid{"port"}
	}
	return d.saveSetting(ctx, "agentPort", port)
}

// Alive is when the aggregator last said it was running; 0 is never.
func (d *DB) Alive(ctx context.Context) (at int64, err error) {
	err = d.setting(ctx, "alive", &at)
	return at, err
}

func (d *DB) SetAlive(ctx context.Context, at int64) error { return d.saveSetting(ctx, "alive", at) }

// setting reads one JSON setting into v, which keeps its value if nothing is stored.
func (d *DB) setting(ctx context.Context, key string, v any) error {
	var value string
	err := d.SQL.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return fromJSON(value, v)
}

func (d *DB) saveSetting(ctx context.Context, key string, v any) error {
	value, err := toJSON(v)
	if err != nil {
		return err
	}
	_, err = d.SQL.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}
