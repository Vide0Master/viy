// Package monitor keeps the latest check results and derives what the page shows.
package monitor

import (
	"maps"
	"reflect"
	"slices"
	"strconv"
	"sync"
	"time"

	viyv1 "github.com/Vide0Master/viy/gen/viy/v1"
	"github.com/Vide0Master/viy/internal/aggregator/checklog"
	"github.com/Vide0Master/viy/internal/aggregator/db"
	"github.com/Vide0Master/viy/internal/status"
)

type Snapshot struct {
	Banner   string
	Defs     []status.Status
	Groups   []db.Group
	Services []ServiceState
}

type ServiceState struct {
	ID      int64      `json:"id"`
	Service db.Service `json:"-"`
	Status  int64      `json:"status"` // what visitors see; 0 is no data
	// Full counts internal checks and statuses too; never better than Status.
	Full   int64        `json:"full"`
	Checks []CheckState `json:"checks"`
	// Maintenance: announced work is going on, so nothing is to be told or counted.
	Maintenance bool `json:"maintenance,omitempty"`
	// Source says what holds Status instead of the checks: "incident",
	// "maintenance", "manual" or "". Auto is what the checks alone say.
	Source string `json:"source,omitempty"`
	Auto   int64  `json:"auto"`
	// Cause and Detail are why Status is what it is, as an event keeps them.
	Cause  string `json:"-"`
	Detail string `json:"-"`
	// Settled: every watched check has as many results as any status may ask for.
	Settled bool `json:"-"`
	// NoDataGrace is how long "no data" may last before it is worth telling.
	NoDataGrace time.Duration `json:"-"`
	FullGrace   time.Duration `json:"-"` // the same for Full
}

type CheckState struct {
	ID     int64               `json:"id"`
	Status int64               `json:"status"`
	Last   *status.Observation `json:"last,omitempty"`
}

type run struct {
	check   db.Check
	history []status.Observation // oldest first
	sent    []int64              // the agent's own timestamps of history
	state   int64
	public  int64 // as state, without the internal statuses

	// log is what the admin reads; oldest first, kept apart from history, which a gap empties.
	log     []checklog.Entry
	lastKey string    // level and reason of the previous run
	keptAt  time.Time // when Keep was last told of this check
}

// LogSize is how many runs of a check the log holds in memory.
const LogSize = 200

// KeepEvery is how seldom Keep hears of the same failure again; a new one is told at once.
const KeepEvery = 5 * time.Minute

// stale is how long after a result its check still counts as watched.
func (r *run) stale() time.Duration {
	return time.Duration(2*r.check.Interval+r.check.Timeout) * time.Second
}

type Monitor struct {
	now func() time.Time
	// Record, if set before the first report, takes every accepted result.
	Record func(check int64, at time.Time, ms float64, ok bool)
	// Release, if set, is told that a status set by hand until data returns is over.
	Release func(service int64)
	// Keep, if set, is told of the runs worth storing: warnings and errors, the same one at most every KeepEvery.
	Keep func(check int64, e checklog.Entry)

	mu        sync.Mutex
	defs      []status.Status
	groups    []db.Group
	services  []db.Service
	runs      map[int64]*run
	windows   []db.Maintenance
	incidents []db.Incident
}

func New(now func() time.Time) *Monitor {
	return &Monitor{now: now, runs: map[int64]*run{}}
}

// Load takes the current configuration. Results survive for checks that did not change.
func (m *Monitor) Load(defs []status.Status, groups []db.Group, services []db.Service) {
	m.mu.Lock()
	defer m.mu.Unlock()
	edited := !reflect.DeepEqual(m.defs, defs)
	runs := map[int64]*run{}
	for _, s := range services {
		for _, c := range s.Checks {
			r := m.runs[c.ID]
			if r == nil || r.check.Revision != c.Revision {
				r = &run{check: c}
			} else if replay := edited || !maps.Equal(r.check.Overrides, c.Overrides); replay {
				r.check = c
				r.state = status.Replay(defs, c.Overrides, r.history)
				r.public = status.Replay(status.Public(defs), c.Overrides, r.history)
			}
			runs[c.ID] = r
		}
	}
	m.defs, m.groups, m.services, m.runs = defs, groups, services, runs
}

// SetMaintenance takes the announced windows.
func (m *Monitor) SetMaintenance(windows []db.Maintenance) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.windows = windows
}

// SetIncidents takes the incidents; unresolved ones may hold statuses.
func (m *Monitor) SetIncidents(incidents []db.Incident) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.incidents = incidents
}

// affected returns how services names the service, if it does.
func affected(services []db.Affected, service int64) (db.Affected, bool) {
	i := slices.IndexFunc(services, func(a db.Affected) bool { return a.ID == service })
	if i < 0 {
		return db.Affected{}, false
	}
	return services[i], true
}

func (m *Monitor) defined(id int64) bool {
	return id != 0 && slices.ContainsFunc(m.defs, func(d status.Status) bool { return d.ID == id })
}

// pin puts on state what an incident, announced work or the admin's own hand
// holds on the service, in that order.
func (m *Monitor) pin(state *ServiceState, s db.Service, now time.Time) {
	var held []int64
	told := map[int64]string{}
	for _, i := range m.incidents {
		a, ok := affected(i.Services, s.ID)
		if !ok || i.Resolved() || !m.defined(a.Status) {
			continue
		}
		held = append(held, a.Status)
		told[a.Status] = i.Title
		if len(i.Updates) > 0 && i.Updates[0].Text != "" {
			told[a.Status] += ": " + i.Updates[0].Text
		}
	}
	// Of several incidents the worst is shown.
	if worst := status.Combine("all", m.defs, held); worst != 0 {
		state.Status, state.Source, state.Detail = worst, "incident", told[worst]
		return
	}
	for _, w := range m.windows {
		a, ok := affected(w.Services, s.ID)
		if !ok || !w.Active(now.Unix()) {
			continue
		}
		state.Status, state.Source, state.Maintenance, state.Detail = a.Status, "maintenance", true, w.Description
		if !m.defined(state.Status) {
			if i := slices.IndexFunc(m.defs, func(d status.Status) bool { return d.Builtin == "maintenance" }); i >= 0 {
				state.Status = m.defs[i].ID
			}
		}
		if next, ok := w.Next(now.Unix()); ok && next.Message != "" {
			state.Detail = next.Message
		}
		return
	}
	if m.defined(s.Manual) {
		state.Status, state.Source = s.Manual, "manual"
	}
}

// why names what a check saw that gave it its status. It carries no address and no error text.
func (m *Monitor) why(id int64, last *status.Observation) (cause, detail string) {
	i := slices.IndexFunc(m.defs, func(d status.Status) bool { return d.ID == id })
	if i < 0 || last == nil {
		return "", ""
	}
	switch m.defs[i].Condition.Kind {
	case status.Failure, status.Code:
		if last.Code != 0 {
			return "code", strconv.Itoa(last.Code)
		}
		return "noanswer", ""
	case status.Slower:
		return "slow", ""
	case status.Expiring:
		return "cert", ""
	}
	return "", ""
}

// release takes a status set by hand off the services whose checks answer well again.
func (m *Monitor) release(now time.Time) (released []int64) {
	for i, s := range m.services {
		if s.Manual == 0 || !s.ManualUntilData {
			continue
		}
		var states []int64
		for _, c := range s.Checks {
			if c.Internal {
				continue
			}
			var state int64
			if r := m.runs[c.ID]; len(r.history) > 0 && now.Sub(r.history[len(r.history)-1].At) <= r.stale() {
				state = r.public
			}
			states = append(states, state)
		}
		combined := status.Combine(s.Rule, m.defs, states)
		if !slices.ContainsFunc(m.defs, func(d status.Status) bool { return d.ID == combined && d.Effect == status.OK }) {
			continue
		}
		// The slice is the caller's of Load; change a copy.
		m.services = slices.Clone(m.services)
		m.services[i].Manual, m.services[i].ManualUntilData = 0, false
		released = append(released, s.ID)
	}
	return released
}

// Specs lists the checks an agent has to run, in page order.
func (m *Monitor) Specs(agent string) []*viyv1.CheckSpec {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*viyv1.CheckSpec
	for _, s := range m.services {
		for _, c := range s.Checks {
			if agent == "" || c.Agent != agent {
				continue
			}
			out = append(out, &viyv1.CheckSpec{Id: c.ID, Revision: c.Revision, Type: c.Type, Target: c.Target,
				IntervalS: uint32(c.Interval), TimeoutS: uint32(c.Timeout), ExpectCode: uint32(c.ExpectCode), SkipVerify: c.SkipVerify,
				Expect: c.Expect, Record: c.Record, Resolver: c.Resolver})
		}
	}
	return out
}

// Report takes results from an agent; offset moves its clock onto ours.
func (m *Monitor) Report(agent string, results []*viyv1.CheckResult, offset time.Duration) {
	now := m.now()
	var released []int64
	defer func() {
		if m.Release != nil {
			for _, id := range released {
				m.Release(id)
			}
		}
	}()
	m.mu.Lock()
	defer m.mu.Unlock()
	// Deferred after the unlock above, so it runs while the lock is still held.
	defer func() { released = m.release(now) }()
	for _, res := range results {
		r := m.runs[res.Id]
		// An agent speaks only for its own checks, and only for their current form.
		if r == nil || agent == "" || r.check.Agent != agent || r.check.Revision != res.Revision {
			continue
		}
		at := time.UnixMilli(res.UnixMs).Add(offset).UTC()
		if at.After(now) {
			at = now.UTC()
		}
		// A resent result may arrive with another offset; its own timestamp gives it away.
		if slices.Contains(r.sent, res.UnixMs) {
			continue
		}
		if n := len(r.history); n > 0 {
			last := r.history[n-1].At
			if !at.After(last) {
				continue
			}
			if at.Sub(last) > r.stale() {
				r.history, r.sent, r.state, r.public = nil, nil, 0, 0
			}
		}
		r.history = append(r.history, observation(at, res))
		r.sent = append(r.sent, res.UnixMs)
		if m.Record != nil {
			m.Record(res.Id, at, float64(res.LatencyMs), res.Ok)
		}
		if drop := len(r.history) - status.MaxCount; drop > 0 {
			r.history, r.sent = r.history[drop:], r.sent[drop:]
		}
		r.state = status.Evaluate(m.defs, r.check.Overrides, r.history, r.state)
		r.public = status.Evaluate(status.Public(m.defs), r.check.Overrides, r.history, r.public)
		m.note(r, at, res)
	}
}

// note puts a run in the log, and tells Keep of it if it is worth storing.
func (m *Monitor) note(r *run, at time.Time, res *viyv1.CheckResult) {
	var effect status.Effect
	if i := slices.IndexFunc(m.defs, func(d status.Status) bool { return d.ID == r.state }); i >= 0 {
		effect = m.defs[i].Effect
	}
	e := checklog.Entry{At: at.UnixMilli(), Level: checklog.Level(res.Ok, effect), Ms: int64(res.LatencyMs), Code: int(res.Code), Error: res.Error}
	if e.Level == "error" || res.Error != "" {
		if e.Reason = checklog.Reason(res.Error); e.Reason == "" {
			e.Reason = "noanswer"
			if res.Code != 0 {
				e.Reason = "code"
			}
		}
	}
	r.log = append(r.log, e)
	if drop := len(r.log) - LogSize; drop > 0 {
		r.log = r.log[drop:]
	}
	key := e.Level + "/" + e.Reason
	if e.Level != "ok" && m.Keep != nil && (key != r.lastKey || at.Sub(r.keptAt) >= KeepEvery) {
		r.keptAt = at
		m.Keep(r.check.ID, e)
	}
	r.lastKey = key
}

// Log returns the last runs of a check, oldest first; nil for a check that is not known.
func (m *Monitor) Log(check int64) []checklog.Entry {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r := m.runs[check]; r != nil {
		return slices.Clone(r.log)
	}
	return nil
}

func observation(at time.Time, res *viyv1.CheckResult) status.Observation {
	o := status.Observation{At: at, OK: res.Ok,
		Latency: time.Duration(res.LatencyMs) * time.Millisecond, Code: int(res.Code), Error: res.Error}
	if res.CertExpiresUnix > 0 {
		o.CertExpires = time.Unix(res.CertExpiresUnix, 0).UTC()
	}
	if c := res.Container; c != nil {
		o.Container = &status.Container{State: c.State, Restarts: int(c.Restarts), CPU: c.CpuPercent, Memory: c.MemoryBytes}
	}
	return o
}

func (m *Monitor) fine(id int64) bool {
	return slices.ContainsFunc(m.defs, func(d status.Status) bool { return d.ID == id && d.Effect == status.OK })
}

// graced adds the grace of one more silent check. A lost check settles "all" at
// once; with "any" a collecting one may still answer.
func graced(so, grace time.Duration, rule string) time.Duration {
	switch {
	case so == 0:
		return grace
	case rule == "any":
		return max(so, grace)
	}
	return min(so, grace)
}

// Snapshot is the page as of now. capable names the agents that are online and run checks.
func (m *Monitor) Snapshot(capable map[string]bool) Snapshot {
	now := m.now()
	m.mu.Lock()
	defer m.mu.Unlock()
	out := Snapshot{Defs: m.defs, Groups: m.groups, Services: []ServiceState{}}
	var all []int64
	for _, s := range m.services {
		state := ServiceState{ID: s.ID, Service: s, Checks: []CheckState{}, Settled: true}
		var ids, shown []int64
		last := map[int64]*status.Observation{} // by the status a check shows
		for _, c := range s.Checks {
			r := m.runs[c.ID]
			cs := CheckState{ID: c.ID}
			var public int64
			if n := len(r.history); n > 0 {
				last := r.history[n-1]
				cs.Last = &last
				if capable[c.Agent] && now.Sub(last.At) <= r.stale() {
					cs.Status, public = r.state, r.public
				}
			}
			need := status.MaxThreshold(m.defs, c.Overrides)
			if cs.Status != 0 {
				state.Settled = state.Settled && len(r.history) >= need
			} else {
				// A silent agent is told soon; a connected one gets time to collect.
				grace := time.Minute
				if capable[c.Agent] {
					grace += time.Duration(need*c.Interval+c.Timeout) * time.Second
				}
				state.FullGrace = graced(state.FullGrace, grace, s.Rule)
				if !c.Internal {
					state.NoDataGrace = graced(state.NoDataGrace, grace, s.Rule)
				}
			}
			state.Checks = append(state.Checks, cs)
			ids = append(ids, cs.Status)
			if !c.Internal {
				last[public] = cs.Last
				shown = append(shown, public)
			}
		}
		state.Status = status.Combine(s.Rule, m.defs, shown)
		state.Full = status.Combine(s.Rule, m.defs, ids)
		switch {
		case state.Status == 0:
			// Good news from internal checks alone says nothing about the service.
			if m.fine(state.Full) {
				state.Full = 0
			}
		case state.Full == 0:
			if !m.fine(state.Status) {
				state.Full = state.Status
			}
		default:
			state.Full = status.Combine("all", m.defs, []int64{state.Full, state.Status})
		}
		if state.NoDataGrace == 0 {
			state.NoDataGrace = time.Minute
		}
		if state.FullGrace == 0 {
			state.FullGrace = time.Minute
		}
		state.Auto = state.Status
		m.pin(&state, s, now)
		if state.Source == "" {
			state.Cause, state.Detail = m.why(state.Status, last[state.Status])
		} else {
			// What is set by hand needs no more results to be sure of.
			state.Cause, state.Settled, state.Full = state.Source, true, state.Status
		}
		out.Services = append(out.Services, state)
		if !state.Maintenance {
			all = append(all, state.Status)
		}
	}
	out.Banner = status.Banner(m.defs, all)
	if len(all) == 0 && len(out.Services) > 0 {
		out.Banner = "maintenance"
	}
	return out
}
