package db

import (
	"context"
	"database/sql"
	"errors"
)

// UpdateChecks says whether Viy may ask GitHub for new releases; on unless turned off.
func (d *DB) UpdateChecks(ctx context.Context) (bool, error) {
	var value string
	err := d.SQL.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = 'update_checks'`).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	return value != "off", err
}

func (d *DB) SetUpdateChecks(ctx context.Context, on bool) error {
	value := "off"
	if on {
		value = "on"
	}
	_, err := d.SQL.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES ('update_checks', ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, value)
	return err
}
