package db

import (
	"context"
	"database/sql"
	"slices"
	"strings"
	"unicode/utf8"
)

const maxText = 2000

var stages = []string{"investigating", "identified", "monitoring", "resolved"}

// Incident is what the administrator tells about a problem.
type Incident struct {
	ID       int64    `json:"id"`
	Title    string   `json:"title"`
	Services []int64  `json:"services"`
	Updates  []Update `json:"updates"` // newest first; the first one gives the stage
}

type Update struct {
	At    int64  `json:"at"` // unix seconds
	Stage string `json:"stage"`
	Text  string `json:"text"`
}

// Maintenance is announced work: its services may fail without it counting.
type Maintenance struct {
	ID          int64   `json:"id"`
	Description string  `json:"description"`
	Start       int64   `json:"start"` // unix seconds
	End         int64   `json:"end"`   // the first second after it
	Services    []int64 `json:"services"`
}

func cleanText(s string) (string, bool) {
	s = strings.TrimSpace(s)
	return s, utf8.RuneCountInString(s) <= maxText
}

// link replaces the services of an incident or a maintenance; each must exist.
func link(ctx context.Context, tx *sql.Tx, table, column string, id int64, services []int64) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE `+column+` = ?`, id); err != nil {
		return err
	}
	given := slices.Clone(services)
	slices.Sort(given)
	for _, service := range slices.Compact(given) {
		res, err := tx.ExecContext(ctx, `INSERT INTO `+table+` (`+column+`, service_id) SELECT ?, id FROM services WHERE id = ?`, id, service)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			if err != nil {
				return err
			}
			return Invalid{"services"}
		}
	}
	return nil
}

// linked reads the services per incident or maintenance.
func (d *DB) linked(ctx context.Context, table, column string) (map[int64][]int64, error) {
	out := map[int64][]int64{}
	err := each(ctx, d.SQL, func(r *sql.Rows) error {
		var id, service int64
		err := r.Scan(&id, &service)
		out[id] = append(out[id], service)
		return err
	}, `SELECT `+column+`, service_id FROM `+table+` ORDER BY `+column+`, service_id`)
	return out, err
}

func addUpdate(ctx context.Context, tx *sql.Tx, id int64, u Update) error {
	text, ok := cleanText(u.Text)
	if !ok {
		return Invalid{"text"}
	}
	if !slices.Contains(stages, u.Stage) {
		return Invalid{"stage"}
	}
	return affected(tx.ExecContext(ctx, `INSERT INTO incident_updates (incident_id, at, stage, body)
		SELECT id, ?, ?, ? FROM incidents WHERE id = ?`, u.At, u.Stage, text, id))
}

// CreateIncident stores a new incident with its first update.
func (d *DB) CreateIncident(ctx context.Context, i *Incident, first Update) error {
	title, ok := cleanName(i.Title)
	if !ok {
		return Invalid{"title"}
	}
	i.Title = title
	return d.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO incidents (title) VALUES (?)`, title)
		if err != nil {
			return err
		}
		if i.ID, err = res.LastInsertId(); err != nil {
			return err
		}
		if err := link(ctx, tx, "incident_services", "incident_id", i.ID, i.Services); err != nil {
			return err
		}
		return addUpdate(ctx, tx, i.ID, first)
	})
}

// SaveIncident changes the title and services of an incident.
func (d *DB) SaveIncident(ctx context.Context, i *Incident) error {
	title, ok := cleanName(i.Title)
	if !ok {
		return Invalid{"title"}
	}
	i.Title = title
	return d.tx(ctx, func(tx *sql.Tx) error {
		if err := affected(tx.ExecContext(ctx, `UPDATE incidents SET title = ? WHERE id = ?`, title, i.ID)); err != nil {
			return err
		}
		return link(ctx, tx, "incident_services", "incident_id", i.ID, i.Services)
	})
}

func (d *DB) AddUpdate(ctx context.Context, id int64, u Update) error {
	return d.tx(ctx, func(tx *sql.Tx) error { return addUpdate(ctx, tx, id, u) })
}

func (d *DB) DeleteIncident(ctx context.Context, id int64) error {
	return affected(d.SQL.ExecContext(ctx, `DELETE FROM incidents WHERE id = ?`, id))
}

// Incidents returns every incident, newest first.
// shortcut: all of them at once; page them when there are thousands.
func (d *DB) Incidents(ctx context.Context) ([]Incident, error) {
	services, err := d.linked(ctx, "incident_services", "incident_id")
	if err != nil {
		return nil, err
	}
	updates := map[int64][]Update{}
	err = each(ctx, d.SQL, func(r *sql.Rows) error {
		var id int64
		var u Update
		err := r.Scan(&id, &u.At, &u.Stage, &u.Text)
		updates[id] = append(updates[id], u)
		return err
	}, `SELECT incident_id, at, stage, body FROM incident_updates ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	out := []Incident{}
	err = each(ctx, d.SQL, func(r *sql.Rows) error {
		var i Incident
		err := r.Scan(&i.ID, &i.Title)
		i.Services, i.Updates = append([]int64{}, services[i.ID]...), updates[i.ID]
		out = append(out, i)
		return err
	}, `SELECT id, title FROM incidents ORDER BY id DESC`)
	return out, err
}

func (d *DB) SaveMaintenance(ctx context.Context, m *Maintenance) error {
	description, ok := cleanText(m.Description)
	switch {
	case !ok || description == "":
		return Invalid{"description"}
	case m.Start <= 0:
		return Invalid{"start"}
	case m.End <= m.Start:
		return Invalid{"end"}
	case len(m.Services) == 0:
		return Invalid{"services"}
	}
	m.Description = description
	return d.tx(ctx, func(tx *sql.Tx) error {
		if m.ID != 0 {
			if err := affected(tx.ExecContext(ctx, `UPDATE maintenance SET description = ?, starts_at = ?, ends_at = ? WHERE id = ?`,
				description, m.Start, m.End, m.ID)); err != nil {
				return err
			}
		} else {
			res, err := tx.ExecContext(ctx, `INSERT INTO maintenance (description, starts_at, ends_at) VALUES (?, ?, ?)`, description, m.Start, m.End)
			if err != nil {
				return err
			}
			if m.ID, err = res.LastInsertId(); err != nil {
				return err
			}
		}
		return link(ctx, tx, "maintenance_services", "maintenance_id", m.ID, m.Services)
	})
}

func (d *DB) DeleteMaintenance(ctx context.Context, id int64) error {
	return affected(d.SQL.ExecContext(ctx, `DELETE FROM maintenance WHERE id = ?`, id))
}

// Maintenances returns every window, the earliest first.
func (d *DB) Maintenances(ctx context.Context) ([]Maintenance, error) {
	services, err := d.linked(ctx, "maintenance_services", "maintenance_id")
	if err != nil {
		return nil, err
	}
	out := []Maintenance{}
	err = each(ctx, d.SQL, func(r *sql.Rows) error {
		var m Maintenance
		err := r.Scan(&m.ID, &m.Description, &m.Start, &m.End)
		m.Services = append([]int64{}, services[m.ID]...)
		out = append(out, m)
		return err
	}, `SELECT id, description, starts_at, ends_at FROM maintenance ORDER BY starts_at, id`)
	return out, err
}
