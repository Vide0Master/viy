package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Vide0Master/viy/internal/status"
)

const (
	keptCopies    = 7
	exportVersion = 1
)

var dailyName = regexp.MustCompile(`^viy-\d{4}-\d{2}-\d{2}\.db$`)

// Copy writes the whole database to a new file; an existing one is left as it is.
func (d *DB) Copy(ctx context.Context, path string) error {
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	// Under another name until it is whole.
	part := path + ".part"
	if err := os.Remove(part); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if _, err := d.SQL.ExecContext(ctx, `VACUUM INTO ?`, part); err != nil {
		return err
	}
	return os.Rename(part, path)
}

// Daily makes the copy of now's UTC day, if there is none, and drops the oldest
// daily copies, copies made before a restore that are older than the history is
// kept, and unfinished ones. Other files in dir are not touched.
func (d *DB) Daily(ctx context.Context, dir string, now time.Time) error {
	if err := d.Copy(ctx, filepath.Join(dir, "viy-"+now.UTC().Format(time.DateOnly)+".db")); err != nil {
		return err
	}
	list, err := os.ReadDir(dir) // sorted by name, so by date
	if err != nil {
		return err
	}
	h, err := d.History(ctx)
	if err != nil {
		return err
	}
	var daily, aged []string
	for _, f := range list {
		var keep time.Duration
		name := f.Name()
		switch {
		case dailyName.MatchString(name):
			daily = append(daily, name)
			continue
		case strings.HasPrefix(name, "before-restore-") && strings.HasSuffix(name, ".db"):
			keep = time.Duration(h.Days) * 24 * time.Hour
		case strings.HasSuffix(name, ".db.part"):
			keep = 24 * time.Hour
		default:
			continue
		}
		info, err := f.Info()
		if err != nil {
			return err
		}
		if now.Sub(info.ModTime()) > keep {
			aged = append(aged, name)
		}
	}
	for _, name := range append(aged, daily[:max(len(daily)-keptCopies, 0)]...) {
		if err := os.Remove(filepath.Join(dir, name)); err != nil {
			return err
		}
	}
	return nil
}

// Exported is the configuration as a file: what is watched and how, without keys
// of agents, the admin account, mail or Telegram. Files of earlier versions have
// no appearance; restoring one leaves the present look alone.
type Exported struct {
	Viy      int             `json:"viy"` // version of this format
	Statuses []status.Status `json:"statuses"`
	Groups   []Group         `json:"groups"`
	Services []Service       `json:"services"`
	// Tags is nil in files of earlier versions.
	Tags []Tag `json:"tags"`

	Appearance *Brand `json:"appearance,omitempty"`
	// ServiceImages holds the logos by kind, with the numbers the services have in this file.
	ServiceImages map[string][]byte `json:"serviceImages"`
}

func (d *DB) Export(ctx context.Context) (e Exported, err error) {
	e.Viy = exportVersion
	if e.Statuses, err = d.Statuses(ctx); err != nil {
		return e, err
	}
	if e.Groups, err = d.Groups(ctx); err != nil {
		return e, err
	}
	if e.Services, err = d.Services(ctx); err != nil {
		return e, err
	}
	if e.Tags, err = d.Tags(ctx); err != nil {
		return e, err
	}
	// Which services hold a tag is written with each service.
	for i := range e.Tags {
		e.Tags[i].Services = nil
	}
	if e.Appearance, err = d.brand(ctx); err != nil {
		return e, err
	}
	e.ServiceImages = map[string][]byte{}
	for _, s := range e.Services {
		for kind, version := range map[string]string{"service": s.Logo, "serviceDark": s.LogoDark} {
			if version == "" {
				continue
			}
			kind = fmt.Sprintf("%s-%d", kind, s.ID)
			if e.ServiceImages[kind], _, err = d.Image(ctx, kind); err != nil {
				return e, err
			}
		}
	}
	return e, nil
}

// prefixed puts the place in the file before a refused field.
func prefixed(err error, place string) error {
	var invalid Invalid
	if errors.As(err, &invalid) {
		return Invalid{place + "." + invalid.Field}
	}
	return err
}

// Restore replaces the configuration with e, all of it or nothing. A status or
// service that has the same number and name as an existing one is that one and
// keeps its history. It returns the agents e names that do not exist here: their
// checks are left without an agent. Callers must not change the configuration meanwhile.
func (d *DB) Restore(ctx context.Context, e Exported) (missing []string, err error) {
	if e.Viy != exportVersion {
		return nil, Invalid{"viy"}
	}
	for _, builtin := range []string{"down", "up", "nodata"} {
		if !slices.ContainsFunc(e.Statuses, func(s status.Status) bool { return s.Builtin == builtin }) {
			return nil, Invalid{"statuses"}
		}
	}
	// Read before the transaction: there is only one connection.
	current, err := d.Export(ctx)
	if err != nil {
		return nil, err
	}
	agents, err := d.Agents(ctx)
	if err != nil {
		return nil, err
	}
	err = d.tx(ctx, func(tx *sql.Tx) error {
		if e.Appearance != nil {
			if err := restoreBrand(ctx, tx, e.Appearance); err != nil {
				return err
			}
		}
		statuses, err := restoreStatuses(ctx, tx, current.Statuses, e.Statuses)
		if err != nil {
			return err
		}
		groups, err := restoreGroups(ctx, tx, e.Groups, statuses)
		if err != nil {
			return err
		}
		var tags map[int64]int64
		if e.Tags != nil {
			if tags, err = restoreTags(ctx, tx, current.Tags, e.Tags); err != nil {
				return err
			}
		}
		have := map[int64]Service{}
		for _, s := range current.Services {
			have[s.ID] = s
		}
		kept := map[int64]bool{}
		services := slices.Clone(e.Services)
		for i := range services {
			s := &services[i]
			if old, ok := have[s.ID]; ok && old.Name == s.Name && !kept[s.ID] {
				kept[s.ID] = true
				continue
			}
			s.ID = 0
		}
		for id := range maps.Keys(have) {
			if !kept[id] {
				if _, err := tx.ExecContext(ctx, `DELETE FROM services WHERE id = ?`, id); err != nil {
					return err
				}
			}
		}
		for i := range services {
			s := &services[i]
			place := fmt.Sprintf("services.%d", i)
			if s.Group != 0 {
				group, ok := groups[s.Group]
				if !ok {
					return Invalid{place + ".group"}
				}
				s.Group = group
			}
			if e.Tags == nil {
				s.Tags = have[s.ID].Tags
			} else {
				var held []int64
				for _, tag := range s.Tags {
					held = append(held, tags[tag])
				}
				s.Tags = held
			}
			s.Checks = slices.Clone(s.Checks)
			for j := range s.Checks {
				c := &s.Checks[j]
				if s.ID == 0 || !slices.ContainsFunc(have[s.ID].Checks, func(old Check) bool { return old.ID == c.ID }) {
					c.ID = 0
				}
				if c.Agent != "" && !slices.Contains(agents, c.Agent) {
					missing = append(missing, c.Agent)
					c.Agent = ""
				}
				overrides := map[int64]status.Override{}
				for id, o := range c.Overrides {
					if now, ok := statuses[id]; ok {
						overrides[now] = o
					}
				}
				c.Overrides = overrides
			}
			if err := saveService(ctx, tx, s); err != nil {
				return prefixed(err, place)
			}
			if _, err := tx.ExecContext(ctx, `UPDATE services SET position = ? WHERE id = ?`, i, s.ID); err != nil {
				return err
			}
			if err := restoreLogos(ctx, tx, e.ServiceImages, e.Services[i].ID, s.ID); err != nil {
				return prefixed(err, place)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.Sort(missing)
	return slices.Compact(missing), nil
}

// restoreStatuses returns the number each status of the file has here.
func restoreStatuses(ctx context.Context, tx *sql.Tx, current, file []status.Status) (map[int64]int64, error) {
	ids := map[int64]int64{}
	kept := map[int64]bool{}
	for i, s := range file {
		place := fmt.Sprintf("statuses.%d", i)
		number := s.ID
		same := slices.IndexFunc(current, func(old status.Status) bool {
			if s.Builtin != "" {
				return old.Builtin == s.Builtin
			}
			return old.Builtin == "" && old.ID == s.ID && old.Name == s.Name
		})
		s.ID = 0
		if same >= 0 {
			s.ID = current[same].ID
		}
		if s.ID != 0 && kept[s.ID] || s.ID == 0 && s.Builtin != "" && s.Builtin != "slow" && s.Builtin != "expiring" {
			return nil, Invalid{place + ".builtin"}
		}
		if err := checkStatus(&s); err != nil {
			return nil, prefixed(err, place)
		}
		if s.ID == 0 {
			if err := insertStatus(ctx, tx, &s, i); err != nil {
				return nil, err
			}
		} else {
			translations, condition, err := statusJSON(&s)
			if err != nil {
				return nil, err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE statuses SET name = ?, translations = ?, icon = ?, color = ?, effect = ?, condition = ?, position = ?, internal = ? WHERE id = ?`,
				s.Name, translations, s.Icon, s.Color, s.Effect, condition, i, s.Internal, s.ID); err != nil {
				return nil, err
			}
		}
		ids[number], kept[s.ID] = s.ID, true
	}
	for _, old := range current {
		// A file of an earlier version knows no maintenance status; it stays.
		if !kept[old.ID] && old.Builtin != "maintenance" {
			if _, err := tx.ExecContext(ctx, `DELETE FROM statuses WHERE id = ?`, old.ID); err != nil {
				return nil, err
			}
		}
	}
	return ids, nil
}

// restoreGroups replaces the groups, which have no history of their own.
func restoreGroups(ctx context.Context, tx *sql.Tx, file []Group, statuses map[int64]int64) (map[int64]int64, error) {
	if _, err := tx.ExecContext(ctx, `DELETE FROM service_groups`); err != nil {
		return nil, err
	}
	ids := map[int64]int64{}
	for i, g := range file {
		name, ok := cleanName(g.Name)
		if !ok {
			return nil, Invalid{fmt.Sprintf("groups.%d.name", i)}
		}
		if field := g.shown(); field != "" {
			return nil, Invalid{fmt.Sprintf("groups.%d.%s", i, field)}
		}
		if g.Display == "worse" {
			// A threshold the file does not hold must not keep the group shut.
			if g.WorseThan = statuses[g.WorseThan]; g.WorseThan == 0 {
				g.Display = "expanded"
			}
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO service_groups (name, display, worse_than, position) VALUES (?, ?, ?, ?)`, name, g.Display, g.WorseThan, i+1)
		if err != nil {
			return nil, err
		}
		if ids[g.ID], err = res.LastInsertId(); err != nil {
			return nil, err
		}
	}
	return ids, nil
}

// restoreLogos gives a restored service the logos the file has for it. A file
// of an earlier version knows of none and leaves them as they are.
func restoreLogos(ctx context.Context, tx *sql.Tx, file map[string][]byte, was, is int64) error {
	if file == nil {
		return nil
	}
	for _, prefix := range []string{"service", "serviceDark"} {
		kind := fmt.Sprintf("%s-%d", prefix, is)
		if _, err := tx.ExecContext(ctx, `DELETE FROM images WHERE kind = ?`, kind); err != nil {
			return err
		}
		if data := file[fmt.Sprintf("%s-%d", prefix, was)]; data != nil {
			if err := saveImage(ctx, tx, kind, data); err != nil {
				return err
			}
		}
	}
	return nil
}
