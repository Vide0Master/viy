// Package monitor keeps the latest check results and derives what the page shows.
package monitor

import (
	"maps"
	"reflect"
	"slices"
	"sync"
	"time"

	viyv1 "github.com/Vide0Master/viy/gen/viy/v1"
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
	ID      int64        `json:"id"`
	Service db.Service   `json:"-"`
	Status  int64        `json:"status"` // 0 is no data
	Checks  []CheckState `json:"checks"`
	// Maintenance: announced work is going on, so nothing is to be told or counted.
	Maintenance bool `json:"maintenance,omitempty"`
	// Settled: every watched check has as many results as any status may ask for.
	Settled bool `json:"-"`
	// NoDataGrace is how long "no data" may last before it is worth telling.
	NoDataGrace time.Duration `json:"-"`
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
}

// stale is how long after a result its check still counts as watched.
func (r *run) stale() time.Duration {
	return time.Duration(2*r.check.Interval+r.check.Timeout) * time.Second
}

type Monitor struct {
	now func() time.Time
	// Record, if set before the first report, takes every accepted result.
	Record func(check int64, at time.Time, ms float64, ok bool)

	mu       sync.Mutex
	defs     []status.Status
	groups   []db.Group
	services []db.Service
	runs     map[int64]*run
	windows  []db.Maintenance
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

func (m *Monitor) maintained(service int64, now time.Time) bool {
	return slices.ContainsFunc(m.windows, func(w db.Maintenance) bool {
		return w.Start <= now.Unix() && now.Unix() < w.End && slices.Contains(w.Services, service)
	})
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
	m.mu.Lock()
	defer m.mu.Unlock()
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
				r.history, r.sent, r.state = nil, nil, 0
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
	}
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

// Snapshot is the page as of now. capable names the agents that are online and run checks.
func (m *Monitor) Snapshot(capable map[string]bool) Snapshot {
	now := m.now()
	m.mu.Lock()
	defer m.mu.Unlock()
	out := Snapshot{Defs: m.defs, Groups: m.groups, Services: []ServiceState{}}
	var all []int64
	for _, s := range m.services {
		state := ServiceState{ID: s.ID, Service: s, Checks: []CheckState{}, Settled: true}
		var ids []int64
		for _, c := range s.Checks {
			r := m.runs[c.ID]
			cs := CheckState{ID: c.ID}
			if n := len(r.history); n > 0 {
				last := r.history[n-1]
				cs.Last = &last
				if capable[c.Agent] && now.Sub(last.At) <= r.stale() {
					cs.Status = r.state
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
				// A lost check settles "all" at once; with "any" a collecting one may still answer.
				switch {
				case state.NoDataGrace == 0:
					state.NoDataGrace = grace
				case s.Rule == "any":
					state.NoDataGrace = max(state.NoDataGrace, grace)
				default:
					state.NoDataGrace = min(state.NoDataGrace, grace)
				}
			}
			state.Checks = append(state.Checks, cs)
			ids = append(ids, cs.Status)
		}
		state.Status = status.Combine(s.Rule, m.defs, ids)
		if state.NoDataGrace == 0 {
			state.NoDataGrace = time.Minute
		}
		state.Maintenance = m.maintained(s.ID, now)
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
