// Package db is the aggregator's SQLite file.
package db

import (
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite" // pure Go driver, no cgo
)

const schema = `
CREATE TABLE IF NOT EXISTS images (kind TEXT PRIMARY KEY, version TEXT NOT NULL, type TEXT NOT NULL, data BLOB NOT NULL);
CREATE TABLE IF NOT EXISTS agents (name TEXT PRIMARY KEY COLLATE NOCASE, token_hash BLOB NOT NULL UNIQUE, created_at INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS agent_settings (agent TEXT PRIMARY KEY COLLATE NOCASE REFERENCES agents(name) ON DELETE CASCADE, value TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS settings (key TEXT PRIMARY KEY, value BLOB NOT NULL);
CREATE TABLE IF NOT EXISTS sessions (hash BLOB PRIMARY KEY, expires_at INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS statuses (id INTEGER PRIMARY KEY AUTOINCREMENT, builtin TEXT NOT NULL, name TEXT NOT NULL,
	translations TEXT NOT NULL, icon TEXT NOT NULL, color TEXT NOT NULL, effect TEXT NOT NULL, condition TEXT NOT NULL, position INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS service_groups (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, position INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS services (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL,
	group_id INTEGER REFERENCES service_groups(id) ON DELETE SET NULL, rule TEXT NOT NULL, position INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS checks (id INTEGER PRIMARY KEY AUTOINCREMENT, service_id INTEGER NOT NULL REFERENCES services(id) ON DELETE CASCADE,
	revision INTEGER NOT NULL, type TEXT NOT NULL, target TEXT NOT NULL, agent TEXT NOT NULL, interval_s INTEGER NOT NULL,
	timeout_s INTEGER NOT NULL, expect_code INTEGER NOT NULL, skip_verify INTEGER NOT NULL, overrides TEXT NOT NULL, position INTEGER NOT NULL);
CREATE TRIGGER IF NOT EXISTS service_images AFTER DELETE ON services BEGIN
	DELETE FROM images WHERE kind IN ('service-' || old.id, 'serviceDark-' || old.id);
END;
CREATE TABLE IF NOT EXISTS notified (service_id INTEGER PRIMARY KEY REFERENCES services(id) ON DELETE CASCADE, status INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS history_hours (series TEXT NOT NULL, hour INTEGER NOT NULL, min REAL NOT NULL, max REAL NOT NULL,
	sum REAL NOT NULL, n INTEGER NOT NULL, fails INTEGER NOT NULL, PRIMARY KEY (series, hour)) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS events (id INTEGER PRIMARY KEY AUTOINCREMENT, service_id INTEGER NOT NULL REFERENCES services(id) ON DELETE CASCADE,
	status INTEGER NOT NULL, effect TEXT NOT NULL, at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS events_by_service ON events (service_id, at);
CREATE TABLE IF NOT EXISTS check_log (check_id INTEGER NOT NULL, at INTEGER NOT NULL, level TEXT NOT NULL, ms INTEGER NOT NULL,
	code INTEGER NOT NULL, reason TEXT NOT NULL, error TEXT NOT NULL);
CREATE INDEX IF NOT EXISTS check_log_by_check ON check_log (check_id, at);
CREATE TABLE IF NOT EXISTS incidents (id INTEGER PRIMARY KEY AUTOINCREMENT, title TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS incident_updates (id INTEGER PRIMARY KEY AUTOINCREMENT, incident_id INTEGER NOT NULL REFERENCES incidents(id) ON DELETE CASCADE,
	at INTEGER NOT NULL, stage TEXT NOT NULL, body TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS incident_services (incident_id INTEGER NOT NULL REFERENCES incidents(id) ON DELETE CASCADE,
	service_id INTEGER NOT NULL REFERENCES services(id) ON DELETE CASCADE, PRIMARY KEY (incident_id, service_id)) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS maintenance (id INTEGER PRIMARY KEY AUTOINCREMENT, description TEXT NOT NULL, starts_at INTEGER NOT NULL, ends_at INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS maintenance_services (maintenance_id INTEGER NOT NULL REFERENCES maintenance(id) ON DELETE CASCADE,
	service_id INTEGER NOT NULL REFERENCES services(id) ON DELETE CASCADE, PRIMARY KEY (maintenance_id, service_id)) WITHOUT ROWID;
-- Who follows an incident or a maintenance, and what they have been told so far.
CREATE TABLE IF NOT EXISTS subscribers (id INTEGER PRIMARY KEY AUTOINCREMENT, kind TEXT NOT NULL, event INTEGER NOT NULL,
	email TEXT NOT NULL, language TEXT NOT NULL, token TEXT NOT NULL UNIQUE, confirmed INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL, asked_at INTEGER NOT NULL, told TEXT NOT NULL, tries INTEGER NOT NULL DEFAULT 0,
	retry_at INTEGER NOT NULL DEFAULT 0, UNIQUE (kind, event, email));
CREATE TABLE IF NOT EXISTS tags (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS service_tags (tag_id INTEGER NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
	service_id INTEGER NOT NULL REFERENCES services(id) ON DELETE CASCADE, PRIMARY KEY (tag_id, service_id)) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS templates (id INTEGER PRIMARY KEY AUTOINCREMENT, value TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS cards (message INTEGER NOT NULL, position INTEGER NOT NULL, service_id INTEGER NOT NULL, line TEXT NOT NULL,
	mark TEXT NOT NULL, open INTEGER NOT NULL, at INTEGER NOT NULL, PRIMARY KEY (message, position)) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS notice_messages (kind TEXT NOT NULL, id INTEGER NOT NULL, chat INTEGER NOT NULL, message INTEGER NOT NULL,
	hash TEXT NOT NULL, PRIMARY KEY (kind, id)) WITHOUT ROWID;
`

// added lists the columns that tables of earlier versions lack.
var added = []struct{ table, column, definition string }{
	{"agents", "address", "TEXT NOT NULL DEFAULT ''"},
	{"incident_services", "status_id", "INTEGER NOT NULL DEFAULT 0"},
	{"maintenance_services", "status_id", "INTEGER NOT NULL DEFAULT 0"},
	{"maintenance", "deadlines", "TEXT NOT NULL DEFAULT '[]'"},
	{"maintenance", "finished", "INTEGER NOT NULL DEFAULT 0"},
	{"maintenance", "notice", "INTEGER NOT NULL DEFAULT 0"},
	{"maintenance", "title", "TEXT NOT NULL DEFAULT ''"},
	{"subscribers", "push", "TEXT NOT NULL DEFAULT ''"},
	{"services", "manual", "INTEGER NOT NULL DEFAULT 0"},
	{"services", "manual_until_data", "INTEGER NOT NULL DEFAULT 0"},
	{"events", "cause", "TEXT NOT NULL DEFAULT ''"},
	{"events", "detail", "TEXT NOT NULL DEFAULT ''"},
	{"services", "translations", "TEXT NOT NULL DEFAULT '{}'"},
	{"services", "view", "TEXT NOT NULL DEFAULT 'history'"},
	{"service_groups", "display", "TEXT NOT NULL DEFAULT 'expanded'"},
	{"service_groups", "worse_than", "INTEGER NOT NULL DEFAULT 0"},
	{"checks", "expect", "TEXT NOT NULL DEFAULT ''"},
	{"checks", "record", "TEXT NOT NULL DEFAULT ''"},
	{"checks", "resolver", "TEXT NOT NULL DEFAULT ''"},
	{"checks", "internal", "INTEGER NOT NULL DEFAULT 0"},
	{"statuses", "internal", "INTEGER NOT NULL DEFAULT 0"},
}

func (d *DB) migrate() error {
	for _, a := range added {
		var n int
		if err := d.SQL.QueryRow(`SELECT count(*) FROM pragma_table_info(?) WHERE name = ?`, a.table, a.column).Scan(&n); err != nil {
			return err
		}
		if n != 0 {
			continue
		}
		if _, err := d.SQL.Exec("ALTER TABLE " + a.table + " ADD COLUMN " + a.column + " " + a.definition); err != nil {
			return err
		}
	}
	return nil
}

type DB struct{ SQL *sql.DB }

// Open opens or creates the database file and its directory.
func Open(path string) (*DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	dsn := "file:" + url.PathEscape(filepath.ToSlash(path)) + "?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)"
	s, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	s.SetMaxOpenConns(1) // one writer, no lock contention
	if _, err := s.Exec(schema); err != nil {
		_ = s.Close()
		return nil, fmt.Errorf("database %s: %w", path, err)
	}
	d := &DB{s}
	err = d.migrate()
	if err == nil {
		err = d.seed()
	}
	if err != nil {
		_ = s.Close()
		return nil, fmt.Errorf("database %s: %w", path, err)
	}
	return d, nil
}

func (d *DB) Close() error { return d.SQL.Close() }
