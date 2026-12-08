// Package status decides what a check, a service and the whole page are showing.
package status

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Effect string

const (
	OK       Effect = "ok"
	Degraded Effect = "degraded"
	Outage   Effect = "outage"
)

type Kind string

const (
	Success Kind = "success"
	Failure Kind = "failure"
	Slower  Kind = "slower"
	Code    Kind = "code"
	// Expiring: the certificate runs out in fewer than Days days.
	Expiring Kind = "expiring"
)

const (
	MaxCount  = 10
	MaxMillis = 60000
	MaxDays   = 365
)

// Condition is met when Count results in a row show the same sign.
type Condition struct {
	Kind   Kind   `json:"kind"`
	Count  int    `json:"count"`
	Millis int    `json:"ms,omitempty"`
	Codes  string `json:"codes,omitempty"`
	Days   int    `json:"days,omitempty"`
}

// Override changes thresholds of one status for one check; zero values inherit.
type Override struct {
	Count  int    `json:"count,omitempty"`
	Millis int    `json:"ms,omitempty"`
	Codes  string `json:"codes,omitempty"`
	Days   int    `json:"days,omitempty"`
}

type Status struct {
	ID           int64             `json:"id"`
	Builtin      string            `json:"builtin,omitempty"`
	Name         string            `json:"name"`
	Translations map[string]string `json:"translations,omitempty"`
	Icon         string            `json:"icon"`
	Color        string            `json:"color"`
	Effect       Effect            `json:"effect"`
	Condition    Condition         `json:"condition"`
	// Internal: only the admin is told; visitors see what the check shows without it.
	Internal bool `json:"internal,omitempty"`
}

// Observation is the outcome of one run of a check.
type Observation struct {
	At      time.Time     `json:"at"`
	OK      bool          `json:"ok"`
	Latency time.Duration `json:"latencyNs"`
	Code    int           `json:"code,omitempty"`
	Error   string        `json:"error,omitempty"`
	// CertExpires is zero when the check saw no certificate.
	CertExpires time.Time  `json:"certExpires,omitzero"`
	Container   *Container `json:"container,omitempty"`
}

// Container is what a Docker check found.
type Container struct {
	State    string  `json:"state"`
	Restarts int     `json:"restarts"`
	CPU      float64 `json:"cpuPercent"`
	Memory   uint64  `json:"memoryBytes"`
}

const noData = "nodata"

// Builtins are the statuses a new installation starts with, in priority order.
func Builtins() []Status {
	return []Status{
		{Builtin: "down", Icon: "cross", Color: "#e5484d", Effect: Outage, Condition: Condition{Kind: Failure, Count: 3}},
		{Builtin: "slow", Icon: "warning", Color: "#d99a00", Effect: Degraded, Condition: Condition{Kind: Slower, Count: 3, Millis: 800}},
		{Builtin: "expiring", Icon: "lock", Color: "#d99a00", Effect: Degraded, Condition: Condition{Kind: Expiring, Count: 1, Days: 14}},
		{Builtin: "up", Icon: "check", Color: "#2fbf71", Effect: OK, Condition: Condition{Kind: Success, Count: 1}},
		// Announced work: set by the admin, never by a check.
		{Builtin: "maintenance", Icon: "wrench", Color: "#2a78d6"},
		{Builtin: noData, Icon: "question", Color: "#8993a4"},
	}
}

func (c Condition) Validate() error {
	if c.Count < 1 || c.Count > MaxCount {
		return errors.New("count must be 1 to 10")
	}
	switch c.Kind {
	case Success, Failure:
		return nil
	case Slower:
		if c.Millis < 1 || c.Millis > MaxMillis {
			return errors.New("milliseconds must be 1 to 60000")
		}
		return nil
	case Code:
		_, err := ParseCodes(c.Codes)
		return err
	case Expiring:
		if c.Days < 1 || c.Days > MaxDays {
			return errors.New("days must be 1 to 365")
		}
		return nil
	}
	return errors.New("unknown condition")
}

// ParseCodes reads a list such as "403, 500-599" into inclusive ranges.
func ParseCodes(s string) ([][2]int, error) {
	bad := errors.New("codes must be numbers 100-599 or ranges, separated by commas")
	if len(s) > 200 {
		return nil, bad
	}
	var out [][2]int
	for part := range strings.SplitSeq(s, ",") {
		from, to, ranged := strings.Cut(strings.TrimSpace(part), "-")
		if !ranged {
			to = from
		}
		a, errA := strconv.Atoi(strings.TrimSpace(from))
		b, errB := strconv.Atoi(strings.TrimSpace(to))
		if errA != nil || errB != nil || a < 100 || b > 599 || a > b {
			return nil, bad
		}
		out = append(out, [2]int{a, b})
	}
	return out, nil
}

func (c Condition) matches(o Observation) bool {
	switch c.Kind {
	case Success:
		return o.OK
	case Failure:
		return !o.OK
	case Slower:
		return o.OK && o.Latency > time.Duration(c.Millis)*time.Millisecond
	case Code:
		ranges, err := ParseCodes(c.Codes)
		return err == nil && slices.ContainsFunc(ranges, func(r [2]int) bool { return o.Code >= r[0] && o.Code <= r[1] })
	case Expiring:
		return !o.CertExpires.IsZero() && o.CertExpires.Sub(o.At) < time.Duration(c.Days)*24*time.Hour
	}
	return false
}

func (c Condition) with(o Override) Condition {
	if o.Count != 0 {
		c.Count = o.Count
	}
	if o.Millis != 0 {
		c.Millis = o.Millis
	}
	if o.Codes != "" {
		c.Codes = o.Codes
	}
	if o.Days != 0 {
		c.Days = o.Days
	}
	return c
}

func (c Condition) holds(history []Observation) bool {
	if c.Count < 1 || len(history) < c.Count {
		return false
	}
	for _, o := range history[len(history)-c.Count:] {
		if !c.matches(o) {
			return false
		}
	}
	return true
}

// MaxThreshold is the longest run of results any status asks of a check.
func MaxThreshold(defs []Status, overrides map[int64]Override) int {
	most := 0
	for _, s := range defs {
		if s.Builtin != noData {
			most = max(most, s.Condition.with(overrides[s.ID]).Count)
		}
	}
	return most
}

// Public are the statuses visitors may be shown, in the same order.
func Public(defs []Status) []Status {
	return slices.DeleteFunc(slices.Clone(defs), func(s Status) bool { return s.Internal })
}

// Evaluate returns the first status in defs whose condition holds at the end of
// history (oldest first), else previous if it still exists, else 0: no data.
func Evaluate(defs []Status, overrides map[int64]Override, history []Observation, previous int64) int64 {
	kept := int64(0)
	for _, s := range defs {
		if s.Builtin == noData {
			continue
		}
		if s.Condition.with(overrides[s.ID]).holds(history) {
			return s.ID
		}
		if s.ID == previous {
			kept = previous
		}
	}
	return kept
}

// Replay evaluates history from its beginning.
func Replay(defs []Status, overrides map[int64]Override, history []Observation) int64 {
	state := int64(0)
	for i := range history {
		state = Evaluate(defs, overrides, history[:i+1], state)
	}
	return state
}

var weight = map[Effect]int{OK: 1, Degraded: 2, Outage: 3}

type ranked struct {
	id               int64
	weight, position int
}

// known splits states into those with a status and a flag for any without.
func known(defs []Status, states []int64) (out []ranked, missing bool) {
	for _, id := range states {
		i := slices.IndexFunc(defs, func(s Status) bool { return s.ID == id && s.Builtin != noData })
		if i < 0 {
			missing = true
			continue
		}
		out = append(out, ranked{id, weight[defs[i].Effect], i})
	}
	return out, missing
}

func worseFirst(a, b ranked) int {
	if a.weight != b.weight {
		return b.weight - a.weight
	}
	return a.position - b.position
}

// Combine gives a service its status from the statuses of its checks.
// "all": every check is needed, so the worst wins. "any": the best wins.
func Combine(rule string, defs []Status, states []int64) int64 {
	found, missing := known(defs, states)
	if len(found) == 0 {
		return 0
	}
	slices.SortFunc(found, worseFirst)
	pick, decisive := found[0], found[0].weight == weight[Outage]
	if rule == "any" {
		// The best is the lightest effect; within it, the one lowest in the list.
		pick = found[len(found)-1]
		decisive = pick.weight == weight[OK]
	}
	if missing && !decisive {
		return 0
	}
	return pick.id
}

// Banner summarises the page: "ok", "degraded", "partial", "major" or "nodata".
func Banner(defs []Status, services []int64) string {
	found, missing := known(defs, services)
	outages, degraded := 0, false
	for _, r := range found {
		outages += btoi(r.weight == weight[Outage])
		degraded = degraded || r.weight == weight[Degraded]
	}
	switch {
	case outages*2 > len(services):
		return "major"
	case outages > 0:
		return "partial"
	case degraded:
		return "degraded"
	case missing || len(services) == 0:
		return noData
	}
	return "ok"
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}
