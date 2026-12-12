package db

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/Vide0Master/viy/internal/status"
)

const maxChecks = 20

type Group struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// Display is how the public page first shows the group: "expanded",
	// "collapsed", or "worse": expanded while a service is worse than WorseThan.
	Display   string `json:"display"`
	WorseThan int64  `json:"worseThan"` // a status; 0 unless Display is "worse"
}

// shown fills in how a group is displayed and reports the field at fault, if any.
func (g *Group) shown() string {
	switch g.Display {
	case "":
		g.Display = "expanded"
	case "expanded", "collapsed", "worse":
	default:
		return "display"
	}
	if g.Display != "worse" {
		g.WorseThan = 0
	}
	return ""
}

type Check struct {
	ID       int64  `json:"id"`
	Revision int64  `json:"revision"`
	Type     string `json:"type"` // "http", "tcp", "tls", "dns", "ping" or "docker"
	Target   string `json:"target"`
	Agent    string `json:"agent"`    // "" is nobody
	Interval int    `json:"interval"` // seconds
	Timeout  int    `json:"timeout"`  // seconds
	// ExpectCode 0 accepts any 2xx or 3xx.
	ExpectCode int                       `json:"expectCode"`
	SkipVerify bool                      `json:"skipVerify"`
	Overrides  map[int64]status.Override `json:"overrides,omitempty"`
	// Expect is a piece of a TLS banner or a value a DNS answer must hold.
	Expect   string `json:"expect"`
	Record   string `json:"record"`   // DNS record type
	Resolver string `json:"resolver"` // DNS server, "" is the agent's own
	// Internal: visitors are told nothing of it.
	Internal bool `json:"internal,omitempty"`
}

type Service struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// Translations of the name; languages without one show Name.
	Translations map[string]string `json:"translations,omitempty"`
	// Manual is a status set by hand, 0 for none; SetManual alone changes it.
	Manual          int64 `json:"manual,omitempty"`
	ManualUntilData bool  `json:"manualUntilData,omitempty"`
	// Logo and LogoDark are the versions of its pictures, kept apart from the service.
	Logo     string `json:"logo,omitempty"`
	LogoDark string `json:"logoDark,omitempty"`
	Group    int64  `json:"group"` // 0 is no group
	Rule     string `json:"rule"`  // "all" or "any"
	// View is what visitors get: "history" (days and graph), "days" (days without the graph) or "status" alone.
	View   string  `json:"view"`
	Checks []Check `json:"checks"`
	Tags   []int64 `json:"tags,omitempty"`
}

func (d *DB) Groups(ctx context.Context) ([]Group, error) {
	out := []Group{}
	err := each(ctx, d.SQL, func(r *sql.Rows) error {
		var g Group
		err := r.Scan(&g.ID, &g.Name, &g.Display, &g.WorseThan)
		out = append(out, g)
		return err
	}, `SELECT id, name, display, worse_than FROM service_groups ORDER BY position, id`)
	return out, err
}

func (d *DB) SaveGroup(ctx context.Context, g *Group) error {
	name, ok := cleanName(g.Name)
	if !ok {
		return Invalid{"name"}
	}
	g.Name = name
	if field := g.shown(); field != "" {
		return Invalid{field}
	}
	if g.Display == "worse" {
		// "No data" has no place in the order, so nothing can be worse than it.
		var n int
		if err := d.SQL.QueryRowContext(ctx, `SELECT count(*) FROM statuses WHERE id = ? AND builtin != 'nodata'`, g.WorseThan).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return Invalid{"worseThan"}
		}
	}
	if g.ID != 0 {
		return affected(d.SQL.ExecContext(ctx, `UPDATE service_groups SET name = ?, display = ?, worse_than = ? WHERE id = ?`, name, g.Display, g.WorseThan, g.ID))
	}
	res, err := d.SQL.ExecContext(ctx, `INSERT INTO service_groups (name, display, worse_than, position)
		VALUES (?, ?, ?, (SELECT coalesce(max(position), 0) + 1 FROM service_groups))`, name, g.Display, g.WorseThan)
	if err != nil {
		return err
	}
	g.ID, err = res.LastInsertId()
	return err
}

func (d *DB) DeleteGroup(ctx context.Context, id int64) error {
	return affected(d.SQL.ExecContext(ctx, `DELETE FROM service_groups WHERE id = ?`, id))
}

// MoveService puts a service into a group (0 is none) and the services in the
// order of ids, both or neither.
func (d *DB) MoveService(ctx context.Context, id, group int64, ids []int64) error {
	return d.tx(ctx, func(tx *sql.Tx) error {
		if group != 0 {
			var n int
			if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM service_groups WHERE id = ?`, group).Scan(&n); err != nil {
				return err
			}
			if n == 0 {
				return Invalid{"group"}
			}
		}
		if err := affected(tx.ExecContext(ctx, `UPDATE services SET group_id = nullif(?, 0) WHERE id = ?`, group, id)); err != nil {
			return err
		}
		return reorder(ctx, tx, "services", ids)
	})
}

func (d *DB) DeleteService(ctx context.Context, id int64) error {
	return affected(d.SQL.ExecContext(ctx, `DELETE FROM services WHERE id = ?`, id))
}

type rowQuerier interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func loadChecks(ctx context.Context, q rowQuerier, add func(service int64, c Check), where string, args ...any) error {
	return each(ctx, q, func(r *sql.Rows) error {
		var c Check
		var service int64
		var overrides string
		if err := r.Scan(&service, &c.ID, &c.Revision, &c.Type, &c.Target, &c.Agent, &c.Interval, &c.Timeout,
			&c.ExpectCode, &c.SkipVerify, &overrides, &c.Expect, &c.Record, &c.Resolver, &c.Internal); err != nil {
			return err
		}
		if err := fromJSON(overrides, &c.Overrides); err != nil {
			return err
		}
		if len(c.Overrides) == 0 {
			c.Overrides = nil
		}
		add(service, c)
		return nil
	}, `SELECT service_id, id, revision, type, target, agent, interval_s, timeout_s, expect_code, skip_verify, overrides, expect, record, resolver, internal
		FROM checks `+where+` ORDER BY position, id`, args...)
}

// Services returns every service with its checks, in page order.
func (d *DB) Services(ctx context.Context) ([]Service, error) {
	out := []Service{}
	at := map[int64]int{}
	err := each(ctx, d.SQL, func(r *sql.Rows) error {
		s := Service{Checks: []Check{}}
		var translations string
		if err := r.Scan(&s.ID, &s.Name, &translations, &s.Group, &s.Rule, &s.View, &s.Logo, &s.LogoDark, &s.Manual, &s.ManualUntilData); err != nil {
			return err
		}
		at[s.ID] = len(out)
		out = append(out, s)
		return fromJSON(translations, &out[len(out)-1].Translations)
	}, `SELECT id, name, translations, coalesce(group_id, 0), rule, view,
		coalesce((SELECT version FROM images WHERE kind = 'service-' || services.id), ''),
		coalesce((SELECT version FROM images WHERE kind = 'serviceDark-' || services.id), ''), manual, manual_until_data
		FROM services ORDER BY position, id`)
	if err != nil {
		return nil, err
	}
	err = each(ctx, d.SQL, func(r *sql.Rows) error {
		var service, tag int64
		err := r.Scan(&service, &tag)
		if i, ok := at[service]; ok {
			out[i].Tags = append(out[i].Tags, tag)
		}
		return err
	}, `SELECT service_id, tag_id FROM service_tags ORDER BY tag_id`)
	if err != nil {
		return nil, err
	}
	err = loadChecks(ctx, d.SQL, func(service int64, c Check) {
		if i, ok := at[service]; ok {
			out[i].Checks = append(out[i].Checks, c)
		}
	}, "")
	return out, err
}

// SaveService creates a service (ID 0) or replaces it with its checks. A check
// that changed gets a new revision; ids and revisions are filled into s.
func (d *DB) SaveService(ctx context.Context, s *Service) error {
	// Work on a copy, so a refused save leaves the caller's service alone.
	next := *s
	if err := d.tx(ctx, func(tx *sql.Tx) error { return saveService(ctx, tx, &next) }); err != nil {
		return err
	}
	*s = next
	return nil
}

func saveService(ctx context.Context, tx *sql.Tx, s *Service) error {
	name, ok := cleanName(s.Name)
	if !ok {
		return Invalid{"name"}
	}
	if s.Rule != "all" && s.Rule != "any" {
		return Invalid{"rule"}
	}
	view := cmp.Or(s.View, "history")
	if view != "history" && view != "days" && view != "status" {
		return Invalid{"view"}
	}
	if len(s.Checks) > maxChecks {
		return Invalid{"checks"}
	}
	if len(s.Checks) > 0 && !slices.ContainsFunc(s.Checks, func(c Check) bool { return !c.Internal }) {
		return Invalid{"internal"}
	}
	translated, ok := cleanTranslations(s.Translations)
	if !ok {
		return Invalid{"translations"}
	}
	translations, err := toJSON(translated)
	if err != nil {
		return err
	}
	s.Name, s.Translations = name, translated
	if s.Checks == nil {
		s.Checks = []Check{}
	}
	// Work on a copy, so a refused save leaves the caller's service alone.
	checks := slices.Clone(s.Checks)
	id := s.ID
	group := sql.NullInt64{Int64: s.Group, Valid: s.Group != 0}
	if group.Valid {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM service_groups WHERE id = ?`, s.Group).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return Invalid{"group"}
		}
	}
	if id == 0 {
		res, err := tx.ExecContext(ctx, `INSERT INTO services (name, translations, group_id, rule, view, position)
			VALUES (?, ?, ?, ?, ?, (SELECT coalesce(max(position), 0) + 1 FROM services))`, name, translations, group, s.Rule, view)
		if err != nil {
			return err
		}
		if id, err = res.LastInsertId(); err != nil {
			return err
		}
	} else if err := affected(tx.ExecContext(ctx, `UPDATE services SET name = ?, translations = ?, group_id = ?, rule = ?, view = ? WHERE id = ?`,
		name, translations, group, s.Rule, view, id)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM service_tags WHERE service_id = ?`, id); err != nil {
		return err
	}
	for _, tag := range s.Tags {
		// One deleted while the form was open is left out.
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO service_tags (tag_id, service_id) SELECT id, ? FROM tags WHERE id = ?`, id, tag); err != nil {
			return err
		}
	}
	old := map[int64]Check{}
	if err := loadChecks(ctx, tx, func(_ int64, c Check) { old[c.ID] = c }, "WHERE service_id = ?", id); err != nil {
		return err
	}
	kept := map[int64]bool{}
	for i := range checks {
		c := &checks[i]
		if err := checkCheck(ctx, tx, c, i); err != nil {
			return err
		}
		previous, mine := old[c.ID]
		if c.ID != 0 && (!mine || kept[c.ID]) {
			return Invalid{fmt.Sprintf("checks.%d.id", i)}
		}
		c.Revision = 1
		if mine {
			kept[c.ID] = true
			c.Revision = previous.Revision
			if !same(previous, *c) {
				c.Revision++
			}
		}
		if err := writeCheck(ctx, tx, id, c, i); err != nil {
			return err
		}
	}
	for old := range old {
		if !kept[old] {
			if _, err := tx.ExecContext(ctx, `DELETE FROM checks WHERE id = ?`, old); err != nil {
				return err
			}
		}
	}
	s.ID, s.Checks, s.View = id, checks, view
	return nil
}

func same(a, b Check) bool {
	return a.Type == b.Type && a.Target == b.Target && a.Agent == b.Agent && a.Interval == b.Interval &&
		a.Timeout == b.Timeout && a.ExpectCode == b.ExpectCode && a.SkipVerify == b.SkipVerify &&
		a.Expect == b.Expect && a.Record == b.Record && a.Resolver == b.Resolver &&
		maps.Equal(a.Overrides, b.Overrides)
}

func writeCheck(ctx context.Context, tx *sql.Tx, service int64, c *Check, position int) error {
	overrides, err := toJSON(c.Overrides)
	if err != nil {
		return err
	}
	args := []any{service, c.Revision, c.Type, c.Target, c.Agent, c.Interval, c.Timeout, c.ExpectCode, c.SkipVerify, overrides, position,
		c.Expect, c.Record, c.Resolver, c.Internal}
	if c.ID != 0 {
		_, err = tx.ExecContext(ctx, `UPDATE checks SET service_id = ?, revision = ?, type = ?, target = ?, agent = ?, interval_s = ?,
			timeout_s = ?, expect_code = ?, skip_verify = ?, overrides = ?, position = ?, expect = ?, record = ?, resolver = ?, internal = ? WHERE id = ?`, append(args, c.ID)...)
		return err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO checks (service_id, revision, type, target, agent, interval_s, timeout_s,
		expect_code, skip_verify, overrides, position, expect, record, resolver, internal) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, args...)
	if err != nil {
		return err
	}
	c.ID, err = res.LastInsertId()
	return err
}

// checkCheck validates one check and normalises it.
func checkCheck(ctx context.Context, tx *sql.Tx, c *Check, i int) error {
	bad := func(field string) error { return Invalid{fmt.Sprintf("checks.%d.%s", i, field)} }
	if field := checkTarget(c); field != "" {
		return bad(field)
	}
	if c.Interval < 5 || c.Interval > 3600 {
		return bad("interval")
	}
	if c.Timeout < 1 || c.Timeout > 60 || c.Timeout > c.Interval {
		return bad("timeout")
	}
	if c.ExpectCode != 0 && (c.ExpectCode < 100 || c.ExpectCode > 599) {
		return bad("expectCode")
	}
	if c.Agent != "" {
		var name string
		err := tx.QueryRowContext(ctx, `SELECT name FROM agents WHERE name = ? COLLATE BINARY`, c.Agent).Scan(&name)
		if errors.Is(err, sql.ErrNoRows) {
			return bad("agent")
		}
		if err != nil {
			return err
		}
	}
	return checkOverrides(ctx, tx, c, bad)
}

func checkOverrides(ctx context.Context, tx *sql.Tx, c *Check, bad func(string) error) error {
	kept := map[int64]status.Override{}
	for id, o := range c.Overrides {
		if o.Count < 0 || o.Count > status.MaxCount || o.Millis < 0 || o.Millis > status.MaxMillis || o.Days < 0 || o.Days > status.MaxDays {
			return bad("overrides")
		}
		if o.Codes != "" {
			if _, err := status.ParseCodes(o.Codes); err != nil {
				return bad("overrides")
			}
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM statuses WHERE id = ?`, id).Scan(&n); err != nil {
			return err
		}
		// A status deleted while the form was open takes its thresholds with it.
		if n == 1 && o != (status.Override{}) {
			kept[id] = o
		}
	}
	c.Overrides = nil
	if len(kept) > 0 {
		c.Overrides = kept
	}
	return nil
}

// SetManual puts a status on a service by hand; 0 takes it off.
func (d *DB) SetManual(ctx context.Context, service, status int64, untilData bool) error {
	return d.tx(ctx, func(tx *sql.Tx) error {
		if err := settable(ctx, tx, status, false); err != nil {
			return err
		}
		return affected(tx.ExecContext(ctx, `UPDATE services SET manual = ?, manual_until_data = ? WHERE id = ?`, status, untilData && status != 0, service))
	})
}
