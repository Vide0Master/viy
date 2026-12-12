package db

import (
	"database/sql"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Vide0Master/viy/internal/status"
)

func httpCheck() Check {
	return Check{Type: "http", Target: "https://example.com/health", Interval: 30, Timeout: 5}
}

func service(checks ...Check) Service { return Service{Name: "Site", Rule: "all", Checks: checks} }

func save(t *testing.T, d *DB, s *Service) {
	t.Helper()
	if err := d.SaveService(ctx, s); err != nil {
		t.Fatal(err)
	}
}

func services(t *testing.T, d *DB) []Service {
	t.Helper()
	s, err := d.Services(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestServiceRoundTrip(t *testing.T) {
	d := temp(t)
	create(t, d, "box")
	g := Group{Name: " Games "}
	if err := d.SaveGroup(ctx, &g); err != nil || g.ID == 0 || g.Name != "Games" {
		t.Fatal(g, err)
	}
	down := builtin(t, d, "down").ID
	web := httpCheck()
	web.Agent, web.ExpectCode, web.SkipVerify = "box", 204, true
	web.Overrides = map[int64]status.Override{down: {Count: 1}}
	s := service(web, Check{Type: "tcp", Target: "mc.example.com:25565", Interval: 60, Timeout: 3})
	s.Group, s.Rule = g.ID, "any"
	save(t, d, &s)
	got := services(t, d)
	if len(got) != 1 || !reflect.DeepEqual(got[0], s) || s.ID == 0 || s.Checks[0].ID == 0 || s.Checks[0].Revision != 1 {
		t.Fatalf("%+v\n%+v", got, s)
	}
}

func TestRevision(t *testing.T) {
	d := temp(t)
	s := service(httpCheck(), httpCheck())
	save(t, d, &s)
	first, second := s.Checks[0].ID, s.Checks[1].ID
	s.Name = "Renamed"
	s.Checks[0].Revision = 99 // the caller cannot choose it
	save(t, d, &s)
	if s.Checks[0].Revision != 1 || s.Checks[0].ID != first {
		t.Fatalf("%+v", s.Checks)
	}
	s.Checks[0].Target = "https://example.org"
	s.Checks = s.Checks[:1]
	save(t, d, &s)
	got := services(t, d)[0].Checks
	if len(got) != 1 || got[0].Revision != 2 || got[0].ID != first {
		t.Fatalf("%+v", got)
	}
	s.Checks = append(s.Checks, httpCheck())
	save(t, d, &s)
	if s.Checks[1].ID == second {
		t.Fatal("check id reused")
	}
}

func TestNewCheckTypes(t *testing.T) {
	d := temp(t)
	check := func(kind, target string) Check { return Check{Type: kind, Target: target, Interval: 30, Timeout: 5} }
	tls := check("tls", "mail.example.com:465")
	tls.Expect, tls.SkipVerify, tls.ExpectCode, tls.Record = " 220 ", true, 200, "A"
	name := check("dns", "_dmarc.example.com")
	name.Record, name.Expect, name.Resolver, name.SkipVerify = "TXT", "v=DMARC1", "1.1.1.1", true
	box := check("docker", "viy-aggregator-1")
	box.Expect = "x"
	s := service(tls, name, box)
	save(t, d, &s)
	got := services(t, d)[0].Checks
	if got[0].Expect != "220" || !got[0].SkipVerify || got[0].ExpectCode != 0 || got[0].Record != "" {
		t.Fatalf("%+v", got[0])
	}
	if got[1].Record != "TXT" || got[1].Expect != "v=DMARC1" || got[1].Resolver != "1.1.1.1" || got[1].SkipVerify {
		t.Fatalf("%+v", got[1])
	}
	if got[2].Target != "viy-aggregator-1" || got[2].Expect != "" {
		t.Fatalf("%+v", got[2])
	}
	changed := services(t, d)[0]
	changed.Checks[1].Resolver = "[2606:4700:4700::1111]:53"
	save(t, d, &changed)
	if changed.Checks[1].Revision != 2 || changed.Checks[0].Revision != 1 {
		t.Fatalf("%+v", changed.Checks)
	}
	for field, c := range map[string]Check{
		"checks.0.target":   check("docker", "../containers/x"),
		"checks.0.record":   {Type: "dns", Target: "example.com", Record: "SOA", Interval: 30, Timeout: 5},
		"checks.0.resolver": {Type: "dns", Target: "example.com", Record: "A", Resolver: "http://x/", Interval: 30, Timeout: 5},
		"checks.0.expect":   {Type: "tls", Target: "h:1", Expect: "a\nb", Interval: 30, Timeout: 5},
	} {
		s := service(c)
		invalid(t, d.SaveService(ctx, &s), field)
	}
	for _, bad := range []Check{check("dns", "http://example.com"), check("tls", "example.com"), check("docker", "")} {
		bad.Record = "A"
		s := service(bad)
		invalid(t, d.SaveService(ctx, &s), "checks.0.target")
	}
}

func TestServiceValidation(t *testing.T) {
	d := temp(t)
	create(t, d, "box")
	other := service(httpCheck())
	save(t, d, &other)
	for field, change := range map[string]func(*Service){
		"name":                func(s *Service) { s.Name = " " },
		"rule":                func(s *Service) { s.Rule = "x" },
		"group":               func(s *Service) { s.Group = 42 },
		"checks":              func(s *Service) { s.Checks = make([]Check, 21) },
		"checks.0.type":       func(s *Service) { s.Checks[0].Type = "gopher" },
		"checks.0.target":     func(s *Service) { s.Checks[0].Target = "ftp://x" },
		"checks.0.interval":   func(s *Service) { s.Checks[0].Interval = 4 },
		"checks.0.timeout":    func(s *Service) { s.Checks[0].Timeout = 31; s.Checks[0].Interval = 30 },
		"checks.0.agent":      func(s *Service) { s.Checks[0].Agent = "BOX" },
		"checks.0.expectCode": func(s *Service) { s.Checks[0].ExpectCode = 42 },
		"checks.0.overrides":  func(s *Service) { s.Checks[0].Overrides = map[int64]status.Override{1: {Count: 11}} },
		"checks.0.id":         func(s *Service) { s.Checks[0].ID = other.Checks[0].ID },
	} {
		s := service(httpCheck())
		change(&s)
		invalid(t, d.SaveService(ctx, &s), field)
	}
	for _, target := range []string{"host", "host:0", "host:70000", ":80", "a b:80"} {
		s := service(Check{Type: "tcp", Target: target, Interval: 30, Timeout: 5})
		invalid(t, d.SaveService(ctx, &s), "checks.0.target")
	}
	for _, target := range []string{"", "example.com", "http://", "https://exa mple.com"} {
		c := httpCheck()
		c.Target = target
		s := service(c)
		invalid(t, d.SaveService(ctx, &s), "checks.0.target")
	}
	missing := service()
	missing.ID = 999
	if err := d.SaveService(ctx, &missing); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if len(services(t, d)) != 1 {
		t.Fatal("something invalid was stored")
	}
}

func TestDeleteGroupKeepsServices(t *testing.T) {
	d := temp(t)
	g := Group{Name: "g"}
	if err := d.SaveGroup(ctx, &g); err != nil {
		t.Fatal(err)
	}
	s := service()
	s.Group = g.ID
	save(t, d, &s)
	if err := d.DeleteGroup(ctx, g.ID); err != nil {
		t.Fatal(err)
	}
	if got := services(t, d); len(got) != 1 || got[0].Group != 0 {
		t.Fatalf("%+v", got)
	}
}

func TestDeleteService(t *testing.T) {
	d := temp(t)
	s := service(httpCheck())
	save(t, d, &s)
	if err := d.DeleteService(ctx, s.ID); err != nil || len(services(t, d)) != 0 {
		t.Fatal(err)
	}
	var n int
	if err := d.SQL.QueryRow(`SELECT count(*) FROM checks`).Scan(&n); err != nil || n != 0 {
		t.Fatal(n, err)
	}
}

func TestDeleteAgentUnassigns(t *testing.T) {
	d := temp(t)
	create(t, d, "box")
	c := httpCheck()
	c.Agent = "box"
	s := service(c)
	save(t, d, &s)
	if err := d.DeleteAgent(ctx, "box"); err != nil {
		t.Fatal(err)
	}
	create(t, d, "box")
	if got := services(t, d)[0].Checks[0]; got.Agent != "" || got.Revision != 2 {
		t.Fatalf("%+v", got)
	}
}

func TestRenameAgentFollowsEverywhere(t *testing.T) {
	d := temp(t)
	token := create(t, d, "box")
	create(t, d, "other")
	c := httpCheck()
	c.Agent = "box"
	s := service(c)
	save(t, d, &s)
	if err := d.SaveAgentSettings(ctx, "box", &AgentSettings{Server: "viy.example.com:9443", Interval: 5, Host: true}); err != nil {
		t.Fatal(err)
	}
	if err := d.AddHours(ctx, map[string]Bucket{AgentSeries("box", "host.cpu.percent"): {N: 1}}); err != nil {
		t.Fatal(err)
	}
	if err := d.RenameAgent(ctx, "box", "crate"); err != nil {
		t.Fatal(err)
	}
	if name, ok, _ := d.LookupToken(ctx, token); !ok || name != "crate" {
		t.Fatal(name, ok)
	}
	if got := services(t, d)[0].Checks[0]; got.Agent != "crate" || got.Revision != 2 {
		t.Fatalf("%+v", got)
	}
	if got, err := d.AgentSettings(ctx, "crate"); err != nil || got == nil {
		t.Fatal(got, err)
	}
	var n int
	if err := d.SQL.QueryRow(`SELECT count(*) FROM history_hours WHERE series LIKE 'agent/crate/%'`).Scan(&n); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	// The name is taken, or is not a name; the same name is no change.
	if err := d.RenameAgent(ctx, "crate", "OTHER"); !errors.Is(err, ErrExists) {
		t.Fatal(err)
	}
	if err := d.RenameAgent(ctx, "crate", "a b"); !errors.Is(err, ErrBadName) {
		t.Fatal(err)
	}
	if err := d.RenameAgent(ctx, "gone", "x"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	// Only the letters' case may change.
	if err := d.RenameAgent(ctx, "crate", "Crate"); err != nil {
		t.Fatal(err)
	}
}

// Overrides of a deleted status go with it, without restarting the check.
func TestDeleteStatusDropsOverrides(t *testing.T) {
	d := temp(t)
	slow := builtin(t, d, "slow").ID
	c := httpCheck()
	c.Overrides = map[int64]status.Override{slow: {Millis: 100}}
	s := service(c)
	save(t, d, &s)
	if err := d.DeleteStatus(ctx, slow); err != nil {
		t.Fatal(err)
	}
	if got := services(t, d)[0].Checks[0]; len(got.Overrides) != 0 || got.Revision != 1 {
		t.Fatalf("%+v", got)
	}
}

func TestReorder(t *testing.T) {
	d := temp(t)
	a, b := service(), service()
	save(t, d, &a)
	save(t, d, &b)
	if err := d.Reorder(ctx, "services", []int64{b.ID, a.ID}); err != nil {
		t.Fatal(err)
	}
	if got := services(t, d); got[0].ID != b.ID {
		t.Fatalf("%+v", got)
	}
	for _, ids := range [][]int64{{a.ID}, {a.ID, a.ID}, {a.ID, 999}, {a.ID, b.ID, 999}} {
		invalid(t, d.Reorder(ctx, "services", ids), "ids")
	}
	invalid(t, d.Reorder(ctx, "agents", nil), "kind")
	var ids []int64
	for _, s := range statuses(t, d) {
		if s.Builtin != "nodata" {
			ids = append([]int64{s.ID}, ids...)
		}
	}
	// "No data" has no place in the priority list.
	if err := d.Reorder(ctx, "statuses", ids); err != nil {
		t.Fatal(err)
	}
	if got := statuses(t, d); got[0].Builtin != "up" || got[4].Builtin != "maintenance" || got[5].Builtin != "nodata" {
		t.Fatalf("%+v", got)
	}
}

func TestOldDatabaseOpens(t *testing.T) {
	path := filepath.Join(t.TempDir(), "viy.db")
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = old.Exec(`CREATE TABLE agents (name TEXT PRIMARY KEY COLLATE NOCASE, token_hash BLOB NOT NULL UNIQUE, created_at INTEGER NOT NULL);
		CREATE TABLE settings (key TEXT PRIMARY KEY, value BLOB NOT NULL);
		CREATE TABLE sessions (hash BLOB PRIMARY KEY, expires_at INTEGER NOT NULL);
		INSERT INTO agents VALUES ('old', x'01', 0)`)
	if err != nil {
		t.Fatal(err)
	}
	_ = old.Close()
	d := open(t, path)
	if names, err := d.Agents(ctx); err != nil || len(names) != 1 || len(statuses(t, d)) != 6 || len(services(t, d)) != 0 {
		t.Fatal(names, err)
	}
}
