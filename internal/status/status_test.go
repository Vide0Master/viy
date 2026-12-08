package status

import (
	"testing"
	"time"
)

const down, slow, expiring, up, nodata = 1, 2, 3, 4, 5

func defs() []Status {
	d := Builtins()
	for i := range d {
		d[i].ID = int64(i + 1)
	}
	return d
}

var (
	ok     = Observation{OK: true, Latency: 10 * time.Millisecond, Code: 200}
	late   = Observation{OK: true, Latency: 900 * time.Millisecond, Code: 200}
	failed = Observation{Code: 503}
)

func replay(t *testing.T, d []Status, want int64, history ...Observation) {
	t.Helper()
	if got := Replay(d, nil, history); got != want {
		t.Fatalf("got %d, want %d", got, want)
	}
}

func TestBuiltins(t *testing.T) {
	d := defs()
	if len(d) != 6 || d[0].Builtin != "down" || d[1].Builtin != "slow" || d[2].Builtin != "expiring" || d[3].Builtin != "up" || d[4].Builtin != "maintenance" || d[5].Builtin != "nodata" {
		t.Fatalf("%+v", d)
	}
	for _, s := range d[:4] {
		if err := s.Condition.Validate(); err != nil || s.Effect == "" || s.Icon == "" || s.Color == "" {
			t.Fatalf("%+v %v", s, err)
		}
	}
}

func TestFirstSuccessIsUp(t *testing.T) { replay(t, defs(), up, ok) }

func TestFailuresBelowThresholdKeep(t *testing.T) {
	replay(t, defs(), up, ok, failed, failed)
	replay(t, defs(), down, ok, failed, failed, failed)
}

func TestNothingMatchedYetIsNoData(t *testing.T) { replay(t, defs(), 0, failed, failed) }

func TestSlowNeedsThreeInARow(t *testing.T) {
	replay(t, defs(), slow, late, late, late)
	replay(t, defs(), up, ok, late, late)
}

// A request that failed slowly is not "slow": only the failure counts.
func TestSlowIgnoresFailures(t *testing.T) {
	f := Observation{Latency: 5 * time.Second}
	replay(t, defs(), up, ok, late, late, f)
}

func TestOrderWins(t *testing.T) {
	forbidden := Status{ID: 9, Effect: Outage, Condition: Condition{Kind: Code, Count: 1, Codes: "403, 500-599"}}
	replay(t, append([]Status{forbidden}, defs()...), 9, Observation{Code: 403})
	replay(t, append([]Status{forbidden}, defs()...), 9, Observation{OK: true, Code: 501})
	replay(t, append([]Status{forbidden}, defs()...), up, ok)
}

func TestOverride(t *testing.T) {
	if got := Evaluate(defs(), map[int64]Override{down: {Count: 1}}, []Observation{failed}, up); got != down {
		t.Fatal(got)
	}
	if got := Evaluate(defs(), map[int64]Override{slow: {Count: 1, Millis: 5}}, []Observation{ok}, 0); got != slow {
		t.Fatal(got)
	}
	// An override left behind by a deleted status changes nothing.
	if got := Evaluate(defs(), map[int64]Override{77: {Count: 1}}, []Observation{ok}, 0); got != up {
		t.Fatal(got)
	}
}

func TestDeletedPrevious(t *testing.T) {
	if got := Evaluate(defs(), nil, []Observation{failed}, 77); got != 0 {
		t.Fatal(got)
	}
	if got := Evaluate(defs(), nil, []Observation{failed}, up); got != up {
		t.Fatal(got)
	}
}

func TestEmptyHistory(t *testing.T) { replay(t, defs(), 0) }

func TestReplay(t *testing.T) { replay(t, defs(), down, ok, failed, failed, failed) }

func combine(t *testing.T, rule string, want int64, states ...int64) {
	t.Helper()
	if got := Combine(rule, defs(), states); got != want {
		t.Fatalf("%s %v: got %d, want %d", rule, states, got, want)
	}
}

func TestCombineAll(t *testing.T) {
	combine(t, "all", down, up, down)
	combine(t, "all", 0, up, 0)
	combine(t, "all", down, down, 0)
	combine(t, "all", slow, up, slow)
	combine(t, "all", up, up, up)
	combine(t, "all", 0)
}

func TestCombineAny(t *testing.T) {
	combine(t, "any", up, up, down)
	combine(t, "any", up, up, 0)
	combine(t, "any", 0, down, 0)
	combine(t, "any", slow, slow, down)
	combine(t, "any", down, down, down)
	combine(t, "any", 0)
}

// Between equal effects the one higher in the list is the worse one.
func TestCombineTie(t *testing.T) {
	d := append(defs(), Status{ID: 9, Effect: Outage})
	if got := Combine("all", d, []int64{9, down}); got != down {
		t.Fatal(got)
	}
	if got := Combine("any", d, []int64{9, down}); got != 9 {
		t.Fatal(got)
	}
}

func TestBanner(t *testing.T) {
	for _, tc := range []struct {
		want     string
		services []int64
	}{
		{"ok", []int64{up}},
		{"degraded", []int64{up, slow}},
		{"degraded", []int64{0, slow}},
		{"partial", []int64{up, up, down}},
		{"partial", []int64{up, down}},
		{"major", []int64{down, down, up}},
		{"nodata", []int64{up, 0}},
		{"nodata", nil},
	} {
		if got := Banner(defs(), tc.services); got != tc.want {
			t.Errorf("%v: %s, want %s", tc.services, got, tc.want)
		}
	}
}

func TestValidate(t *testing.T) {
	for _, bad := range []Condition{
		{Kind: Success, Count: 0}, {Kind: Failure, Count: 11},
		{Kind: Slower, Count: 1}, {Kind: Slower, Count: 1, Millis: 60001},
		{Kind: Code, Count: 1}, {Kind: Code, Count: 1, Codes: "abc"}, {Kind: Code, Count: 1, Codes: "600"},
		{Kind: Code, Count: 1, Codes: "500-400"}, {Kind: Code, Count: 1, Codes: "403,"},
		{Kind: "x", Count: 1},
	} {
		if bad.Validate() == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

func TestMaxThreshold(t *testing.T) {
	d := Builtins()
	for i := range d {
		d[i].ID = int64(i + 1)
	}
	if got := MaxThreshold(d, nil); got != 3 {
		t.Fatal(got)
	}
	if got := MaxThreshold(d, map[int64]Override{1: {Count: 7}}); got != 7 {
		t.Fatal(got)
	}
}

func TestExpiringCertificate(t *testing.T) {
	at := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	cert := func(days int) Observation { return Observation{At: at, OK: true, CertExpires: at.AddDate(0, 0, days)} }
	replay(t, defs(), expiring, cert(13))
	replay(t, defs(), up, cert(15))
	replay(t, defs(), up, ok) // no certificate seen
	if got := Replay(defs(), map[int64]Override{expiring: {Days: 30}}, []Observation{cert(20)}); got != expiring {
		t.Fatal(got)
	}
	for _, bad := range []Condition{{Kind: Expiring, Count: 1}, {Kind: Expiring, Count: 1, Days: 366}} {
		if bad.Validate() == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}
