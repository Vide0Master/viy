package db

import (
	"context"
	"database/sql"
)

// CardLine is one line of a sent message that told of a problem. While open,
// the message waits to learn that its service recovered.
type CardLine struct {
	Message, Service int64
	Position         int
	Line, Mark       string
	Open             bool
	At               int64 // unix seconds the message went out
}

// maxCardAge is how long a message may wait; Telegram stops allowing edits anyway.
const maxCardAge = 30 * 24 * 60 * 60

// SaveCard remembers the lines of a message and forgets messages too old to wait.
func (d *DB) SaveCard(ctx context.Context, lines []CardLine) error {
	return d.tx(ctx, func(tx *sql.Tx) error {
		for _, l := range lines {
			if _, err := tx.ExecContext(ctx, `DELETE FROM cards WHERE at < ?`, l.At-maxCardAge); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO cards (message, position, service_id, line, mark, open, at)
				VALUES (?, ?, ?, ?, ?, ?, ?)`, l.Message, l.Position, l.Service, l.Line, l.Mark, l.Open, l.At); err != nil {
				return err
			}
		}
		return nil
	})
}

// CloseCards marks every line still waiting for the service and returns, whole,
// the messages that changed. A message with nothing left to wait for is forgotten.
func (d *DB) CloseCards(ctx context.Context, service int64, mark func(at int64) string) (out [][]CardLine, err error) {
	err = d.tx(ctx, func(tx *sql.Tx) error {
		var all []CardLine
		if err := each(ctx, tx, func(r *sql.Rows) error {
			var l CardLine
			err := r.Scan(&l.Message, &l.Position, &l.Service, &l.Line, &l.Mark, &l.Open, &l.At)
			all = append(all, l)
			return err
		}, `SELECT message, position, service_id, line, mark, open, at FROM cards
			WHERE message IN (SELECT message FROM cards WHERE service_id = ? AND open) ORDER BY message, position`, service); err != nil {
			return err
		}
		for start, end := 0, 0; start < len(all); start = end {
			waiting := false
			for end = start; end < len(all) && all[end].Message == all[start].Message; end++ {
				if l := &all[end]; l.Service == service && l.Open {
					l.Open, l.Mark = false, mark(l.At)
					if _, err := tx.ExecContext(ctx, `UPDATE cards SET open = 0, mark = ? WHERE message = ? AND position = ?`,
						l.Mark, l.Message, l.Position); err != nil {
						return err
					}
				}
				waiting = waiting || all[end].Open
			}
			out = append(out, all[start:end])
			if !waiting {
				if _, err := tx.ExecContext(ctx, `DELETE FROM cards WHERE message = ?`, all[start].Message); err != nil {
					return err
				}
			}
		}
		return nil
	})
	return out, err
}
