package db

import (
	"context"
	"database/sql"
	"slices"
)

const maxTemplates = 100

// Template is an incident or a maintenance written beforehand. It only fills a
// form, so it keeps no dates, and services removed meanwhile are simply not offered.
type Template struct {
	ID       int64      `json:"id"`
	Kind     string     `json:"kind"` // "incident" or "maintenance"
	Title    string     `json:"title"`
	Services []Affected `json:"services"`
	// Tags are applied to whatever holds them then, each with a status; Overrides
	// give a service another one, for as long as a tag brings it in.
	Tags      []Affected `json:"tags,omitempty"`
	Overrides []Affected `json:"overrides,omitempty"`
	// An incident's.
	Stage string `json:"stage,omitempty"`
	Text  string `json:"text,omitempty"`
	// A maintenance's; both in seconds.
	Description string `json:"description,omitempty"`
	Duration    int64  `json:"duration,omitempty"`
	Notice      int64  `json:"notice,omitempty"`
}

func (d *DB) SaveTemplate(ctx context.Context, t *Template) error {
	title, named := cleanName(t.Title)
	text, short := cleanText(t.Text)
	description, brief := cleanText(t.Description)
	incident := t.Kind == "incident"
	switch {
	case !incident && t.Kind != "maintenance":
		return Invalid{"kind"}
	case !named:
		return Invalid{"title"}
	case incident && !slices.Contains(stages, t.Stage):
		return Invalid{"stage"}
	case !short:
		return Invalid{"text"}
	case !brief:
		return Invalid{"description"}
	case t.Duration < 0:
		return Invalid{"duration"}
	case t.Notice < 0:
		return Invalid{"notice"}
	}
	t.Title, t.Text, t.Description = title, text, description
	t.Services = append([]Affected{}, t.Services...)
	return d.tx(ctx, func(tx *sql.Tx) error {
		for _, a := range slices.Concat(t.Services, t.Tags, t.Overrides) {
			if err := settable(ctx, tx, a.Status, !incident); err != nil {
				return err
			}
		}
		value, err := toJSON(t)
		if err != nil {
			return err
		}
		if t.ID != 0 {
			return affected(tx.ExecContext(ctx, `UPDATE templates SET value = ? WHERE id = ?`, value, t.ID))
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO templates (value) SELECT ? WHERE (SELECT count(*) FROM templates) < ?`, value, maxTemplates)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			if err != nil {
				return err
			}
			return Invalid{"templates"}
		}
		t.ID, err = res.LastInsertId()
		return err
	})
}

func (d *DB) DeleteTemplate(ctx context.Context, id int64) error {
	return affected(d.SQL.ExecContext(ctx, `DELETE FROM templates WHERE id = ?`, id))
}

// Templates returns them all, the oldest first.
func (d *DB) Templates(ctx context.Context) ([]Template, error) {
	out := []Template{}
	err := each(ctx, d.SQL, func(r *sql.Rows) error {
		var id int64
		var value string
		if err := r.Scan(&id, &value); err != nil {
			return err
		}
		var t Template
		if err := fromJSON(value, &t); err != nil {
			return err
		}
		t.ID = id // the stored text of a new one has none yet
		out = append(out, t)
		return nil
	}, `SELECT id, value FROM templates ORDER BY id`)
	return out, err
}
