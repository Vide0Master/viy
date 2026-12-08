// Package issues is what the administrator should know is wrong: with the
// agents, their servers, and what Viy itself sends and keeps.
package issues

import (
	"cmp"
	"context"
	"math"
	"regexp"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/Vide0Master/viy/internal/aggregator/db"
	"github.com/Vide0Master/viy/internal/aggregator/hub"
	"github.com/Vide0Master/viy/internal/aggregator/metrics"
)

const (
	every    = 15 * time.Second
	patience = 2 * time.Minute // how long a trouble lasts before it is worth a message
	forget   = 24 * time.Hour  // a reported failure nothing has repeated
	grace    = time.Minute     // for agents to connect after a start
	busyFor  = 15 * time.Minute
)

type Issue struct {
	Kind    string    `json:"kind"`
	Subject string    `json:"subject,omitempty"` // an agent's name
	Detail  string    `json:"detail,omitempty"`
	Since   time.Time `json:"since"`
}

type key struct{ kind, subject string }

type failure struct {
	detail string
	at     time.Time
}

type entry struct {
	Issue
	told bool
}

// Board keeps nothing on disk: a restart finds the troubles again.
type Board struct {
	Now     func() time.Time
	Sources Sources
	// Tell, if set, passes new troubles and ended ones on; an error is tried again.
	Tell func(ctx context.Context, opened, closed []Issue) error

	mu       sync.Mutex
	reported map[key]failure
	current  map[key]*entry
	closed   []Issue  // told about, and over since
	busy     sync.Map // agent name to the time its processor was first seen loaded
}

// Report records that something failed, or with nil that it works. A nil Board ignores it.
func (b *Board) Report(kind, subject string, err error) {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if err == nil {
		delete(b.reported, key{kind, subject})
		return
	}
	if b.reported == nil {
		b.reported = map[key]failure{}
	}
	b.reported[key{kind, subject}] = failure{err.Error(), b.Now()}
}

func (b *Board) refresh(ctx context.Context) {
	now := b.Now()
	found := b.Sources.derive(ctx, now, &b.busy)
	b.mu.Lock()
	defer b.mu.Unlock()
	for k, f := range b.reported {
		if now.Sub(f.at) > forget {
			delete(b.reported, k)
			continue
		}
		found = append(found, Issue{Kind: k.kind, Subject: k.subject, Detail: f.detail})
	}
	next := map[key]*entry{}
	for _, i := range found {
		k := key{i.Kind, i.Subject}
		e := b.current[k]
		if e == nil {
			i.Since = now
			e = &entry{Issue: i}
		}
		e.Detail = i.Detail
		next[k] = e
	}
	for k, e := range b.current {
		if next[k] == nil && e.told {
			b.closed = append(b.closed, e.Issue)
		}
	}
	b.current = next
}

func ordered(list []Issue) []Issue {
	slices.SortFunc(list, func(a, b Issue) int {
		return cmp.Or(a.Since.Compare(b.Since), cmp.Compare(a.Subject, b.Subject), cmp.Compare(a.Kind, b.Kind))
	})
	return list
}

// List is what is wrong now.
func (b *Board) List(ctx context.Context) []Issue {
	b.refresh(ctx)
	b.mu.Lock()
	defer b.mu.Unlock()
	out := []Issue{}
	for _, e := range b.current {
		out = append(out, e.Issue)
	}
	return ordered(out)
}

// Step looks again and passes on what is due.
func (b *Board) Step(ctx context.Context) {
	b.refresh(ctx)
	if b.Tell == nil {
		return
	}
	now := b.Now()
	b.mu.Lock()
	var due []*entry
	var opened []Issue
	for _, e := range b.current {
		// A flood and a stranger with a key do not wait.
		urgent := e.Kind == "agentBlocked" || e.Kind == "agentAddress"
		if !e.told && (urgent || now.Sub(e.Since) >= patience) {
			due, opened = append(due, e), append(opened, e.Issue)
		}
	}
	closed := slices.Clone(b.closed)
	b.mu.Unlock()
	if len(opened)+len(closed) == 0 || b.Tell(ctx, ordered(opened), ordered(closed)) != nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, e := range due {
		e.told = true
	}
	b.closed = b.closed[min(len(closed), len(b.closed)):]
}

func (b *Board) Run(ctx context.Context) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			b.Step(ctx)
		}
	}
}

// Sources is where troubles are read from; any of them may be left out.
type Sources struct {
	Agents   func() []hub.AgentStatus
	Series   func(agent, name string, now time.Time) []metrics.Point
	Limits   func(ctx context.Context) (db.Limits, error)
	Telegram func() string // why the bot fails, "" when it does not
	Started  time.Time
	Version  string // the aggregator's own
}

// The branch a build was made on says nothing about its code; web/src/rules.ts does the same.
var branch = regexp.MustCompile(`(\+[0-9a-f]+)\..*$`)

func build(version string) string { return branch.ReplaceAllString(version, "$1") }

func (s Sources) derive(ctx context.Context, now time.Time, busy *sync.Map) []Issue {
	var out []Issue
	add := func(kind, subject, detail string) {
		out = append(out, Issue{Kind: kind, Subject: subject, Detail: detail})
	}
	var limits db.Limits
	if s.Limits != nil {
		limits, _ = s.Limits(ctx) // unreadable limits warn of nothing; the database says so elsewhere
	}
	var agents []hub.AgentStatus
	if s.Agents != nil {
		agents = s.Agents()
	}
	percent := func(v float64) string { return strconv.Itoa(int(math.Floor(v))) + "%" }
	for _, a := range agents {
		switch {
		case a.BlockedUntil.After(now):
			add("agentBlocked", a.Name, a.IP)
		case a.Refused != "" && now.Sub(a.RefusedAt) < patience:
			add("agentAddress", a.Name, a.Refused)
		case !a.Online:
			if now.Sub(s.Started) >= grace {
				add("agentOffline", a.Name, "")
			}
		}
		if a.SettingsError != "" {
			add("agentSettings", a.Name, a.SettingsError)
		}
		if a.Online && s.Version != "" && a.Version != "" && build(a.Version) != build(s.Version) {
			add("agentVersion", a.Name, a.Version)
		}
		if !a.Online || s.Series == nil {
			busy.Delete(a.Name)
			continue
		}
		// Loaded on average over the minutes kept, and so for long enough.
		points := s.Series(a.Name, "host.cpu.percent", now)
		sum := 0.0
		for _, p := range points {
			sum += p.V
		}
		if limits.CPU > 0 && len(points) > 0 && sum/float64(len(points)) >= float64(limits.CPU) {
			first, _ := busy.LoadOrStore(a.Name, points[0].T)
			if now.Sub(first.(time.Time)) >= busyFor {
				add("cpu", a.Name, percent(sum/float64(len(points))))
			}
		} else {
			busy.Delete(a.Name)
		}
		// Memory comes and goes: it is short only when it stays so.
		if points := s.Series(a.Name, "host.mem.percent", now); limits.Memory > 0 && len(points) > 1 && points[len(points)-1].T.Sub(points[0].T) >= 4*time.Minute {
			lowest := slices.MinFunc(points, func(x, y metrics.Point) int { return cmp.Compare(x.V, y.V) })
			if lowest.V >= float64(limits.Memory) {
				add("memory", a.Name, percent(points[len(points)-1].V))
			}
		}
		if points := s.Series(a.Name, "host.disk.percent", now); limits.Disk > 0 && len(points) > 0 && points[len(points)-1].V >= float64(limits.Disk) {
			add("disk", a.Name, percent(points[len(points)-1].V))
		}
	}
	if s.Telegram != nil {
		if why := s.Telegram(); why != "" {
			add("telegram", "", why)
		}
	}
	return out
}
