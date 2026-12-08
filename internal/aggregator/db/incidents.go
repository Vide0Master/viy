package db

import (
	"context"
	"database/sql"
	"slices"
	"strings"
	"unicode/utf8"
)

const maxText = 2000

var stages = []string{"reported", "investigating", "identified", "monitoring", "resolved"}

// Incident is what the administrator tells about a problem.
type Incident struct {
	ID       int64      `json:"id"`
	Title    string     `json:"title"`
	Services []Affected `json:"services"`
	Updates  []Update   `json:"updates"` // newest first; the first one gives the stage
}

// Affected is a service an incident or a maintenance names, with the status it
// holds meanwhile. 0 leaves an incident's service to its checks and gives a
// maintained one the maintenance status.
type Affected struct {
	ID     int64 `json:"id"`
	Status int64 `json:"status"`
}

// Resolved says that nothing is pinned any more.
func (i Incident) Resolved() bool { return len(i.Updates) > 0 && i.Updates[0].Stage == "resolved" }

type Update struct {
	ID    int64  `json:"id"`
	At    int64  `json:"at"` // unix seconds
	Stage string `json:"stage"`
	Text  string `json:"text"`
}

// Maintenance is announced work: its services may fail without it counting.
type Maintenance struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"` // "" only for work planned by an earlier version
	Description string `json:"description"`
	Start       int64  `json:"start"` // unix seconds
	// End is the first second after it: the last deadline, or when it was
	// finished by hand. 0 goes on until finished. It is never taken from a client.
	End int64 `json:"end"`
	// Notice is how many seconds before its start the work is announced; 0 is at once.
	Notice    int64      `json:"notice"`
	Deadlines []Deadline `json:"deadlines"` // in order; each one missed gives way to the next
	Finished  bool       `json:"finished"`
	Services  []Affected `json:"services"`
}

// Deadline is when the work is announced to end, and what to say while it is the next one.
type Deadline struct {
	At      int64  `json:"at"`
	Message string `json:"message"`
}

const maxDeadlines = 10

// Active says whether the work is going on.
func (m Maintenance) Active(now int64) bool { return m.Start <= now && (m.End == 0 || now < m.End) }

// Next is the deadline being awaited; false with none.
func (m Maintenance) Next(now int64) (Deadline, bool) {
	for _, d := range m.Deadlines {
		if d.At > now {
			return d, true
		}
	}
	return Deadline{}, false
}

func cleanText(s string) (string, bool) {
	s = strings.TrimSpace(s)
	return s, utf8.RuneCountInString(s) <= maxText
}

// link replaces the services of an incident or a maintenance; each must exist.
func link(ctx context.Context, tx *sql.Tx, table, column string, id int64, services []Affected, maintenance bool) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE `+column+` = ?`, id); err != nil {
		return err
	}
	seen := map[int64]bool{}
	for _, a := range services {
		if seen[a.ID] {
			continue
		}
		seen[a.ID] = true
		if err := settable(ctx, tx, a.Status, maintenance); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO `+table+` (`+column+`, service_id, status_id) SELECT ?, id, ? FROM services WHERE id = ?`, id, a.Status, a.ID)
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
func (d *DB) linked(ctx context.Context, table, column string) (map[int64][]Affected, error) {
	out := map[int64][]Affected{}
	err := each(ctx, d.SQL, func(r *sql.Rows) error {
		var id int64
		var a Affected
		err := r.Scan(&id, &a.ID, &a.Status)
		out[id] = append(out[id], a)
		return err
	}, `SELECT `+column+`, service_id, status_id FROM `+table+` ORDER BY `+column+`, service_id`)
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
		if err := link(ctx, tx, "incident_services", "incident_id", i.ID, i.Services, false); err != nil {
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
		return link(ctx, tx, "incident_services", "incident_id", i.ID, i.Services, false)
	})
}

func (d *DB) AddUpdate(ctx context.Context, id int64, u Update) error {
	return d.tx(ctx, func(tx *sql.Tx) error { return addUpdate(ctx, tx, id, u) })
}

// EditUpdate corrects the words of an update. When it was said and at what stage
// stay, and followers are not written to again: a letter cannot be taken back.
func (d *DB) EditUpdate(ctx context.Context, incident, update int64, text string) error {
	text, ok := cleanText(text)
	if !ok {
		return Invalid{"text"}
	}
	return affected(d.SQL.ExecContext(ctx, `UPDATE incident_updates SET body = ? WHERE id = ? AND incident_id = ?`, text, update, incident))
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
		err := r.Scan(&id, &u.ID, &u.At, &u.Stage, &u.Text)
		updates[id] = append(updates[id], u)
		return err
	}, `SELECT incident_id, id, at, stage, body FROM incident_updates ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	out := []Incident{}
	err = each(ctx, d.SQL, func(r *sql.Rows) error {
		var i Incident
		err := r.Scan(&i.ID, &i.Title)
		i.Services, i.Updates = append([]Affected{}, services[i.ID]...), updates[i.ID]
		out = append(out, i)
		return err
	}, `SELECT id, title FROM incidents ORDER BY id DESC`)
	return out, err
}

func (d *DB) SaveMaintenance(ctx context.Context, m *Maintenance) error {
	description, ok := cleanText(m.Description)
	title, named := cleanName(m.Title)
	switch {
	case !named:
		return Invalid{"title"}
	case !ok || description == "":
		return Invalid{"description"}
	case m.Start <= 0:
		return Invalid{"start"}
	case m.Notice < 0:
		return Invalid{"notice"}
	case len(m.Deadlines) > maxDeadlines:
		return Invalid{"deadlines"}
	case len(m.Services) == 0:
		return Invalid{"services"}
	}
	m.Title, m.Description, m.End = title, description, 0
	deadlines := []Deadline{}
	for _, x := range m.Deadlines {
		message, ok := cleanText(x.Message)
		if !ok || x.At <= max(m.Start, m.End) {
			return Invalid{"deadlines"}
		}
		deadlines, m.End = append(deadlines, Deadline{x.At, message}), x.At
	}
	m.Deadlines = deadlines
	text, err := toJSON(deadlines)
	if err != nil {
		return err
	}
	return d.tx(ctx, func(tx *sql.Tx) error {
		if m.ID != 0 {
			// One finished by hand stays finished when edited.
			if err := affected(tx.ExecContext(ctx, `UPDATE maintenance SET title = ?, description = ?, starts_at = ?, notice = ?, deadlines = ?,
				ends_at = CASE WHEN finished THEN ends_at ELSE ? END WHERE id = ?`, title, description, m.Start, m.Notice, text, m.End, m.ID)); err != nil {
				return err
			}
		} else {
			res, err := tx.ExecContext(ctx, `INSERT INTO maintenance (title, description, starts_at, notice, deadlines, ends_at) VALUES (?, ?, ?, ?, ?, ?)`, title, description, m.Start, m.Notice, text, m.End)
			if err != nil {
				return err
			}
			if m.ID, err = res.LastInsertId(); err != nil {
				return err
			}
		}
		return link(ctx, tx, "maintenance_services", "maintenance_id", m.ID, m.Services, true)
	})
}

// FinishMaintenance ends the work now; one not yet begun is thereby called off.
func (d *DB) FinishMaintenance(ctx context.Context, id, now int64) error {
	return affected(d.SQL.ExecContext(ctx, `UPDATE maintenance SET finished = 1, ends_at = ? WHERE id = ? AND (ends_at = 0 OR ends_at > ?)`, now, id, now))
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
		var deadlines string
		if err := r.Scan(&m.ID, &m.Title, &m.Description, &m.Start, &m.End, &deadlines, &m.Finished, &m.Notice); err != nil {
			return err
		}
		m.Services = append([]Affected{}, services[m.ID]...)
		if err := fromJSON(deadlines, &m.Deadlines); err != nil {
			return err
		}
		// A window of an earlier version had only its end.
		if len(m.Deadlines) == 0 && m.End != 0 && !m.Finished {
			m.Deadlines = []Deadline{{At: m.End}}
		}
		out = append(out, m)
		return nil
	}, `SELECT id, title, description, starts_at, ends_at, deadlines, finished, notice FROM maintenance ORDER BY starts_at, id`)
	return out, err
}
