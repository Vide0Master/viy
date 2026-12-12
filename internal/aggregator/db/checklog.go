package db

import (
	"context"
	"database/sql"

	"github.com/Vide0Master/viy/internal/aggregator/checklog"
)

// AddCheckLog stores a warning or an error of a check.
func (d *DB) AddCheckLog(ctx context.Context, check int64, e checklog.Entry) error {
	_, err := d.SQL.ExecContext(ctx, `INSERT INTO check_log (check_id, at, level, ms, code, reason, error) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		check, e.At, e.Level, e.Ms, e.Code, e.Reason, e.Error)
	return err
}

// CheckLog returns what is stored of a check from since (unix milliseconds) on, oldest first; at most the newest thousand.
func (d *DB) CheckLog(ctx context.Context, check, since int64) ([]checklog.Entry, error) {
	out := []checklog.Entry{}
	err := each(ctx, d.SQL, func(r *sql.Rows) error {
		var e checklog.Entry
		err := r.Scan(&e.At, &e.Level, &e.Ms, &e.Code, &e.Reason, &e.Error)
		out = append(out, e)
		return err
	}, `SELECT at, level, ms, code, reason, error FROM (SELECT rowid, * FROM check_log WHERE check_id = ? AND at >= ? ORDER BY at DESC, rowid DESC LIMIT 1000) ORDER BY at, rowid`, check, since)
	return out, err
}
