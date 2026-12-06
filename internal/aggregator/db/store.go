package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"
)

// Invalid is a refused value; Field names it the way the API does.
type Invalid struct{ Field string }

func (e Invalid) Error() string { return "invalid " + e.Field }

const maxName = 80

func cleanName(s string) (string, bool) {
	s = strings.TrimSpace(s)
	return s, s != "" && utf8.RuneCountInString(s) <= maxName
}

func (d *DB) tx(ctx context.Context, do func(*sql.Tx) error) error {
	tx, err := d.SQL.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := do(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// affected turns a statement that changed nothing into ErrNotFound.
func affected(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(ErrNotFound, err)
	}
	return nil
}

// each runs a query and calls scan once per row; the single connection is free again on return.
func each(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, scan func(*sql.Rows) error, query string, args ...any) error {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// toJSON and fromJSON store small structured columns; empty maps stay empty text.
func toJSON(v any) (string, error) {
	data, err := json.Marshal(v)
	return string(data), err
}

func fromJSON(s string, v any) error { return json.Unmarshal([]byte(s), v) }

var tables = map[string]struct{ name, ids string }{
	"statuses": {"statuses", `SELECT id FROM statuses WHERE builtin != 'nodata'`},
	"groups":   {"service_groups", `SELECT id FROM service_groups`},
	"services": {"services", `SELECT id FROM services`},
}

// Reorder puts statuses, groups or services in the given order; ids must name each exactly once.
func (d *DB) Reorder(ctx context.Context, kind string, ids []int64) error {
	return d.tx(ctx, func(tx *sql.Tx) error { return reorder(ctx, tx, kind, ids) })
}

func reorder(ctx context.Context, tx *sql.Tx, kind string, ids []int64) error {
	t, ok := tables[kind]
	if !ok {
		return Invalid{"kind"}
	}
	var have []int64
	err := each(ctx, tx, func(r *sql.Rows) error {
		var id int64
		err := r.Scan(&id)
		have = append(have, id)
		return err
	}, t.ids)
	if err != nil {
		return err
	}
	given := slices.Clone(ids)
	slices.Sort(given)
	slices.Sort(have)
	if !slices.Equal(given, have) {
		return Invalid{"ids"}
	}
	for i, id := range ids {
		if _, err := tx.ExecContext(ctx, `UPDATE `+t.name+` SET position = ? WHERE id = ?`, i, id); err != nil {
			return err
		}
	}
	return nil
}
