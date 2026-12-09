package db

import (
	"context"
	"database/sql"
)

// NoticeMessage is the message in the status chat that tells of one incident or one maintenance.
type NoticeMessage struct {
	Kind    string // "incident" or "maintenance"
	ID      int64
	Chat    int64
	Message int64
	Hash    string // of the text the message holds now
}

// NoticeMessages returns every message kept, which is only those of what is still going on.
func (d *DB) NoticeMessages(ctx context.Context) ([]NoticeMessage, error) {
	out := []NoticeMessage{}
	err := each(ctx, d.SQL, func(r *sql.Rows) error {
		var m NoticeMessage
		err := r.Scan(&m.Kind, &m.ID, &m.Chat, &m.Message, &m.Hash)
		out = append(out, m)
		return err
	}, `SELECT kind, id, chat, message, hash FROM notice_messages`)
	return out, err
}

func (d *DB) SaveNoticeMessage(ctx context.Context, m NoticeMessage) error {
	_, err := d.SQL.ExecContext(ctx, `INSERT INTO notice_messages (kind, id, chat, message, hash) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(kind, id) DO UPDATE SET chat = excluded.chat, message = excluded.message, hash = excluded.hash`, m.Kind, m.ID, m.Chat, m.Message, m.Hash)
	return err
}

func (d *DB) ForgetNoticeMessage(ctx context.Context, kind string, id int64) error {
	_, err := d.SQL.ExecContext(ctx, `DELETE FROM notice_messages WHERE kind = ? AND id = ?`, kind, id)
	return err
}
