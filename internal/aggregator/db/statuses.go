package db

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Vide0Master/viy/internal/status"
)

var ErrBuiltin = errors.New("this status cannot be deleted")

var (
	icons   = []string{"check", "cross", "warning", "question", "clock", "lock", "fire", "wrench", "pause", "info"}
	colorRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

func (d *DB) seed() error {
	ctx := context.Background()
	return d.tx(ctx, func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM statuses`).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			for i, s := range status.Builtins() {
				if err := insertStatus(ctx, tx, &s, i); err != nil {
					return err
				}
			}
		}
		if err := addExpiring(ctx, tx, n != 0); err != nil {
			return err
		}
		return addMaintenance(ctx, tx)
	})
}

// addMaintenance gives an earlier installation the status of announced work; it cannot be deleted.
func addMaintenance(ctx context.Context, tx *sql.Tx) error {
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM statuses WHERE builtin = 'maintenance'`).Scan(&n); err != nil || n > 0 {
		return err
	}
	for _, s := range status.Builtins() {
		if s.Builtin == "maintenance" {
			return insertStatus(ctx, tx, &s, 0)
		}
	}
	return nil
}

// settable refuses a status that cannot be put on a service by hand.
func settable(ctx context.Context, tx execer, id int64, maintenance bool) error {
	if id == 0 {
		return nil
	}
	var builtin string
	err := tx.QueryRowContext(ctx, `SELECT builtin FROM statuses WHERE id = ?`, id).Scan(&builtin)
	if errors.Is(err, sql.ErrNoRows) || err == nil && (builtin == "nodata" || builtin == "maintenance" && !maintenance) {
		return Invalid{"status"}
	}
	return err
}

// addExpiring gives an earlier installation the certificate status, once: one
// the admin deleted must not come back.
func addExpiring(ctx context.Context, tx *sql.Tx, earlier bool) error {
	res, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO settings (key, value) VALUES ('builtin.expiring', 'true')`)
	if err != nil {
		return err
	}
	if added, err := res.RowsAffected(); err != nil || added == 0 || !earlier {
		return err
	}
	// Just before "up", so it shows on a check that otherwise passes.
	var position int
	if err := tx.QueryRowContext(ctx, `SELECT position FROM statuses WHERE builtin = 'up'`).Scan(&position); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE statuses SET position = position + 1 WHERE position >= ?`, position); err != nil {
		return err
	}
	for _, s := range status.Builtins() {
		if s.Builtin == "expiring" {
			return insertStatus(ctx, tx, &s, position)
		}
	}
	return nil
}

func insertStatus(ctx context.Context, tx *sql.Tx, s *status.Status, position int) error {
	translations, condition, err := statusJSON(s)
	if err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO statuses (builtin, name, translations, icon, color, effect, condition, position, internal)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, s.Builtin, s.Name, translations, s.Icon, s.Color, s.Effect, condition, position, s.Internal)
	if err != nil {
		return err
	}
	s.ID, err = res.LastInsertId()
	return err
}

func statusJSON(s *status.Status) (translations, condition string, err error) {
	if translations, err = toJSON(s.Translations); err != nil {
		return "", "", err
	}
	condition, err = toJSON(s.Condition)
	return translations, condition, err
}

// Statuses returns all statuses in priority order, "no data" last.
func (d *DB) Statuses(ctx context.Context) ([]status.Status, error) {
	var out []status.Status
	err := each(ctx, d.SQL, func(r *sql.Rows) error {
		var s status.Status
		var translations, condition string
		if err := r.Scan(&s.ID, &s.Builtin, &s.Name, &translations, &s.Icon, &s.Color, &s.Effect, &condition, &s.Internal); err != nil {
			return err
		}
		out = append(out, s)
		last := &out[len(out)-1]
		return errors.Join(fromJSON(translations, &last.Translations), fromJSON(condition, &last.Condition))
	}, `SELECT id, builtin, name, translations, icon, color, effect, condition, internal FROM statuses ORDER BY builtin = 'nodata', builtin = 'maintenance', position, id`)
	return out, err
}

// SaveStatus creates a status (ID 0, placed first) or replaces one. Which builtin
// it is never changes.
func (d *DB) SaveStatus(ctx context.Context, s *status.Status) error {
	return d.tx(ctx, func(tx *sql.Tx) error {
		s.Builtin = ""
		if s.ID != 0 {
			err := tx.QueryRowContext(ctx, `SELECT builtin FROM statuses WHERE id = ?`, s.ID).Scan(&s.Builtin)
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			if err != nil {
				return err
			}
		}
		if err := checkStatus(s); err != nil {
			return err
		}
		if s.ID == 0 {
			var first int
			if err := tx.QueryRowContext(ctx, `SELECT coalesce(min(position), 0) FROM statuses`).Scan(&first); err != nil {
				return err
			}
			return insertStatus(ctx, tx, s, first-1)
		}
		translations, condition, err := statusJSON(s)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE statuses SET name = ?, translations = ?, icon = ?, color = ?, effect = ?, condition = ?, internal = ? WHERE id = ?`,
			s.Name, translations, s.Icon, s.Color, s.Effect, condition, s.Internal, s.ID)
		return err
	})
}

func checkStatus(s *status.Status) error {
	s.Name = strings.TrimSpace(s.Name)
	// A builtin without a name of its own is shown with the translated one.
	if utf8.RuneCountInString(s.Name) > maxName || s.Name == "" && s.Builtin == "" {
		return Invalid{"name"}
	}
	translations, ok := cleanTranslations(s.Translations)
	if !ok {
		return Invalid{"translations"}
	}
	s.Translations = translations
	if !slices.Contains(icons, s.Icon) {
		return Invalid{"icon"}
	}
	if !colorRe.MatchString(s.Color) {
		return Invalid{"color"}
	}
	// Hiding an outage would tell visitors that all is well while it is not.
	if s.Internal && (s.Effect != status.Degraded || s.Builtin == "nodata" || s.Builtin == "maintenance") {
		return Invalid{"internal"}
	}
	if s.Builtin == "nodata" || s.Builtin == "maintenance" {
		s.Effect, s.Condition = "", status.Condition{}
		return nil
	}
	if s.Effect != status.OK && s.Effect != status.Degraded && s.Effect != status.Outage {
		return Invalid{"effect"}
	}
	if s.Condition.Validate() != nil {
		return Invalid{"condition"}
	}
	return nil
}

// DeleteStatus removes a status and the thresholds checks had set for it.
func (d *DB) DeleteStatus(ctx context.Context, id int64) error {
	return d.tx(ctx, func(tx *sql.Tx) error {
		var builtin string
		err := tx.QueryRowContext(ctx, `SELECT builtin FROM statuses WHERE id = ?`, id).Scan(&builtin)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if builtin != "" && builtin != "slow" && builtin != "expiring" {
			return ErrBuiltin
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM statuses WHERE id = ?`, id); err != nil {
			return err
		}
		// What was set to it falls back to what the checks say.
		for _, query := range []string{
			`UPDATE services SET manual = 0, manual_until_data = 0 WHERE manual = ?`,
			`UPDATE incident_services SET status_id = 0 WHERE status_id = ?`,
			`UPDATE maintenance_services SET status_id = 0 WHERE status_id = ?`,
		} {
			if _, err := tx.ExecContext(ctx, query, id); err != nil {
				return err
			}
		}
		changed := map[int64]map[int64]status.Override{}
		err = each(ctx, tx, func(r *sql.Rows) error {
			var check int64
			var text string
			var o map[int64]status.Override
			if err := r.Scan(&check, &text); err != nil {
				return err
			}
			if err := fromJSON(text, &o); err != nil {
				return err
			}
			if _, ok := o[id]; ok {
				delete(o, id)
				changed[check] = o
			}
			return nil
		}, `SELECT id, overrides FROM checks`)
		if err != nil {
			return err
		}
		for check, o := range changed {
			text, err := toJSON(o)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE checks SET overrides = ? WHERE id = ?`, text, check); err != nil {
				return err
			}
		}
		return nil
	})
}

// cleanTranslations drops the empty ones and refuses what no page can show.
func cleanTranslations(in map[string]string) (map[string]string, bool) {
	out := map[string]string{}
	for lang, text := range in {
		text = strings.TrimSpace(text)
		if lang != "en" && lang != "uk" && lang != "ru" || utf8.RuneCountInString(text) > maxName {
			return nil, false
		}
		if text != "" {
			out[lang] = text
		}
	}
	if len(out) == 0 {
		return nil, true
	}
	return out, true
}
