package db

import (
	"context"
	"database/sql"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	maxTags    = 50
	maxTagName = 40
)

// Tag is the administrator's own word for a set of services; visitors never see it.
type Tag struct {
	ID       int64   `json:"id"`
	Name     string  `json:"name"`
	Services []int64 `json:"services"`
}

// Tags returns them by name.
func (d *DB) Tags(ctx context.Context) ([]Tag, error) {
	held := map[int64][]int64{}
	err := each(ctx, d.SQL, func(r *sql.Rows) error {
		var tag, service int64
		err := r.Scan(&tag, &service)
		held[tag] = append(held[tag], service)
		return err
	}, `SELECT tag_id, service_id FROM service_tags ORDER BY service_id`)
	if err != nil {
		return nil, err
	}
	out := []Tag{}
	err = each(ctx, d.SQL, func(r *sql.Rows) error {
		var t Tag
		err := r.Scan(&t.ID, &t.Name)
		t.Services = append([]int64{}, held[t.ID]...)
		out = append(out, t)
		return err
	}, `SELECT id, name FROM tags`)
	slices.SortFunc(out, func(a, b Tag) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return out, err
}

func tagName(s string) (string, bool) {
	s = strings.TrimSpace(s)
	return s, s != "" && utf8.RuneCountInString(s) <= maxTagName
}

// SaveTag creates a tag (ID 0) or renames it, and gives it these services.
// One removed meanwhile is left out.
func (d *DB) SaveTag(ctx context.Context, t *Tag) error {
	name, ok := tagName(t.Name)
	if !ok {
		return Invalid{"name"}
	}
	// Read first: there is only one connection. Changes are made one at a time.
	all, err := d.Tags(ctx)
	if err != nil {
		return err
	}
	// Compared here: SQLite folds the case of Latin letters only.
	if slices.ContainsFunc(all, func(o Tag) bool { return o.ID != t.ID && strings.EqualFold(o.Name, name) }) {
		return Invalid{"name"}
	}
	if t.ID == 0 && len(all) >= maxTags {
		return Invalid{"tags"}
	}
	id := t.ID
	err = d.tx(ctx, func(tx *sql.Tx) error {
		if id != 0 {
			if err := affected(tx.ExecContext(ctx, `UPDATE tags SET name = ? WHERE id = ?`, name, id)); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM service_tags WHERE tag_id = ?`, id); err != nil {
				return err
			}
		} else {
			res, err := tx.ExecContext(ctx, `INSERT INTO tags (name) VALUES (?)`, name)
			if err != nil {
				return err
			}
			if id, err = res.LastInsertId(); err != nil {
				return err
			}
		}
		for _, service := range t.Services {
			if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO service_tags (tag_id, service_id) SELECT ?, id FROM services WHERE id = ?`, id, service); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	t.ID, t.Name = id, name
	t.Services = []int64{}
	return each(ctx, d.SQL, func(r *sql.Rows) error {
		var service int64
		err := r.Scan(&service)
		t.Services = append(t.Services, service)
		return err
	}, `SELECT service_id FROM service_tags WHERE tag_id = ? ORDER BY service_id`, id)
}

func (d *DB) DeleteTag(ctx context.Context, id int64) error {
	return affected(d.SQL.ExecContext(ctx, `DELETE FROM tags WHERE id = ?`, id))
}

// restoreTags replaces the tags with those of a file and returns the number each
// has here; one with the same number and name stays the same, so templates keep it.
func restoreTags(ctx context.Context, tx *sql.Tx, current, file []Tag) (map[int64]int64, error) {
	if len(file) > maxTags {
		return nil, Invalid{"tags"}
	}
	ids := map[int64]int64{}
	kept := map[int64]bool{}
	for i, t := range file {
		name, ok := tagName(t.Name)
		if !ok || slices.ContainsFunc(file[:i], func(o Tag) bool { return strings.EqualFold(strings.TrimSpace(o.Name), name) }) {
			return nil, Invalid{"tags"}
		}
		if slices.ContainsFunc(current, func(o Tag) bool { return o.ID == t.ID && o.Name == name }) && !kept[t.ID] {
			ids[t.ID], kept[t.ID] = t.ID, true
			continue
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO tags (name) VALUES (?)`, name)
		if err != nil {
			return nil, err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return nil, err
		}
		ids[t.ID], kept[id] = id, true
	}
	for _, old := range current {
		if !kept[old.ID] {
			if _, err := tx.ExecContext(ctx, `DELETE FROM tags WHERE id = ?`, old.ID); err != nil {
				return nil, err
			}
		}
	}
	return ids, nil
}
