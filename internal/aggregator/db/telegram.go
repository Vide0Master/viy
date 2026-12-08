package db

import (
	"context"
	"database/sql"
	"errors"
)

// Telegram is the notification settings. The token has to be kept as it is: sending needs it.
type Telegram struct {
	Token, Bot       string // Bot is the username, without @
	ChatID, ThreadID int64  // ChatID 0 is not bound
	Chat             string // title shown to the admin
	Language         string // "en", "uk" or "ru"
	// The administrator's private chat, told what is wrong with Viy and its servers.
	AdminID int64
	Admin   string
}

const saveTelegram = `INSERT INTO settings (key, value) VALUES ('telegram', ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`

// A service deleted meanwhile is simply not remembered.
const setNotified = `INSERT INTO notified (service_id, status) SELECT id, ? FROM services WHERE id = ?
	ON CONFLICT(service_id) DO UPDATE SET status = excluded.status`

func (d *DB) Telegram(ctx context.Context) (Telegram, error) {
	t := Telegram{Language: "en"}
	var value string
	err := d.SQL.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = 'telegram'`).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return t, nil
	}
	if err != nil {
		return t, err
	}
	return t, fromJSON(value, &t)
}

func (d *DB) SaveTelegram(ctx context.Context, t Telegram) error {
	value, err := toJSON(t)
	if err != nil {
		return err
	}
	_, err = d.SQL.ExecContext(ctx, saveTelegram, value)
	return err
}

// BindTelegram saves the settings and replaces everything the chat is taken to know.
func (d *DB) BindTelegram(ctx context.Context, t Telegram, sent map[int64]int64) error {
	value, err := toJSON(t)
	if err != nil {
		return err
	}
	return d.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, saveTelegram, value); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM notified; DELETE FROM cards`); err != nil {
			return err
		}
		for service, status := range sent {
			if _, err := tx.ExecContext(ctx, setNotified, status, service); err != nil {
				return err
			}
		}
		return nil
	})
}

// Notified is the last status sent for each service; 0 is "no data".
func (d *DB) Notified(ctx context.Context) (map[int64]int64, error) {
	out := map[int64]int64{}
	err := each(ctx, d.SQL, func(r *sql.Rows) error {
		var service, status int64
		err := r.Scan(&service, &status)
		out[service] = status
		return err
	}, `SELECT service_id, status FROM notified`)
	return out, err
}

func (d *DB) SetNotified(ctx context.Context, service, status int64) error {
	_, err := d.SQL.ExecContext(ctx, setNotified, status, service)
	return err
}
