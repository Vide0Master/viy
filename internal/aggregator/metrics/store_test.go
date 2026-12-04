package metrics

import (
	"math"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)

func TestOutOfOrderIsSorted(t *testing.T) {
	s := NewStore(5 * time.Minute)
	s.Add("a", "m", Point{now.Add(-time.Second), 1}, now)
	s.Add("a", "m", Point{now.Add(-3 * time.Second), 3}, now)
	got := s.Series("a", "m", now)
	if len(got) != 2 || got[0].V != 3 || got[1].V != 1 {
		t.Fatalf("got %v", got)
	}
}

func TestSameSecondOverwrites(t *testing.T) {
	s := NewStore(5 * time.Minute)
	s.Add("a", "m", Point{now.Add(100 * time.Millisecond), 1}, now)
	s.Add("a", "m", Point{now.Add(900 * time.Millisecond), 2}, now)
	got := s.Series("a", "m", now)
	if len(got) != 1 || got[0].V != 2 || !got[0].T.Equal(now) {
		t.Fatalf("got %v", got)
	}
}

func TestExpiry(t *testing.T) {
	s := NewStore(5 * time.Minute)
	if s.Add("a", "m", Point{now.Add(-5*time.Minute - time.Second), 1}, now) {
		t.Fatal("too old point accepted")
	}
	if !s.Add("a", "m", Point{now, 1}, now) {
		t.Fatal("current point rejected")
	}
	if got := s.Series("a", "m", now.Add(5*time.Minute+time.Second)); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}

func TestRejectsBadValues(t *testing.T) {
	s := NewStore(5 * time.Minute)
	for _, p := range []Point{
		{now, math.NaN()},
		{now, math.Inf(1)},
		{now.Add(10 * time.Second), 1},
	} {
		if s.Add("a", "m", p, now) {
			t.Fatalf("accepted %v", p)
		}
	}
}

func TestPointJSON(t *testing.T) {
	b, err := Point{now, 1.5}.MarshalJSON()
	if err != nil || string(b) != `{"t":1796385600000,"v":1.5}` {
		t.Fatalf("got %s %v", b, err)
	}
}

// A resend after reconnect must not be reported as news.
func TestUnchangedPointIsNotNews(t *testing.T) {
	s := NewStore(5 * time.Minute)
	s.Add("a", "m", Point{now, 1}, now)
	if s.Add("a", "m", Point{now, 1}, now) {
		t.Fatal("same point reported as a change")
	}
	if !s.Add("a", "m", Point{now, 2}, now) {
		t.Fatal("changed value not reported")
	}
}

func TestForget(t *testing.T) {
	s := NewStore(5 * time.Minute)
	s.Add("a", "m", Point{now, 1}, now)
	s.Add("b", "m", Point{now, 1}, now)
	s.Forget("a")
	if len(s.Series("a", "m", now)) != 0 || len(s.Series("b", "m", now)) != 1 {
		t.Fatal("wrong series forgotten")
	}
}
