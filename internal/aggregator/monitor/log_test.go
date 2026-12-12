package monitor

import (
	"testing"
	"time"

	viyv1 "github.com/Vide0Master/viy/gen/viy/v1"
	"github.com/Vide0Master/viy/internal/aggregator/checklog"
)

func (e *env) fail(errText string, code uint32) {
	e.now = e.now.Add(10 * time.Second)
	r := e.result(false, 0)
	r.Error, r.Code = errText, code
	e.m.Report("alpha", []*viyv1.CheckResult{r}, 0)
}

func levels(log []checklog.Entry) (out []string) {
	for _, e := range log {
		out = append(out, e.Level)
	}
	return out
}

func TestLogMarksRunsAndWordsFailures(t *testing.T) {
	e := setup()
	e.run(20, true)
	e.fail("dial tcp 1.2.3.4:5: connect: connection refused", 0)
	e.fail("", 503)
	e.fail("", 0)
	got := e.m.Log(1)
	if len(got) != 4 || levels(got)[0] != "ok" || levels(got)[1] != "error" {
		t.Fatal(got)
	}
	if got[0].Ms != 20 || got[1].Reason != "refused" || got[2].Reason != "code" || got[2].Code != 503 || got[3].Reason != "noanswer" {
		t.Fatal(got)
	}
	// Slower than the status allows for long enough: the passing runs say so.
	e = setup()
	e.run(900, true, true, true)
	if l := levels(e.m.Log(1)); l[0] != "ok" || l[2] != "warn" {
		t.Fatal(l)
	}
}

func TestLogKeepsTheLastRunsOnly(t *testing.T) {
	e := setup()
	for range 3 {
		e.run(5, make([]bool, 100)...)
	}
	got := e.m.Log(1)
	if len(got) != LogSize || got[len(got)-1].At != e.now.UnixMilli() || got[0].At >= got[1].At {
		t.Fatal(len(got), got[0].At, got[len(got)-1].At)
	}
	if e.m.Log(99) != nil {
		t.Fatal("log of an unknown check")
	}
}

func TestLogKeepsWarningsAndErrorsToStore(t *testing.T) {
	e := setup()
	var kept []checklog.Entry
	e.m.Keep = func(check int64, entry checklog.Entry) { kept = append(kept, entry) }
	e.run(5, true)
	// Ten seconds apart and alike: the first is kept, the rest are not.
	e.fail("connection refused", 0)
	e.fail("connection refused", 0)
	e.fail("connection refused", 0)
	if len(kept) != 1 || kept[0].Level != "error" {
		t.Fatal(kept)
	}
	// Another reason is news, and so is the same one after a quiet while.
	e.fail("i/o timeout", 0)
	if len(kept) != 2 {
		t.Fatal(kept)
	}
	e.now = e.now.Add(KeepEvery)
	e.fail("i/o timeout", 0)
	if len(kept) != 3 {
		t.Fatal(kept)
	}
	// A good run is not kept, and the next failure is kept again.
	e.run(5, true)
	e.fail("i/o timeout", 0)
	if len(kept) != 4 {
		t.Fatal(kept)
	}
}
