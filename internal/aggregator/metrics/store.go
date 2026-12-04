// Package metrics keeps the fresh tier: one point per second, in memory.
package metrics

import (
	"encoding/json"
	"math"
	"slices"
	"sync"
	"time"
)

// maxAhead tolerates small clock differences; anything further ahead is bogus.
const maxAhead = 5 * time.Second

type Point struct {
	T time.Time
	V float64
}

func (p Point) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		T int64   `json:"t"`
		V float64 `json:"v"`
	}{p.T.UnixMilli(), p.V})
}

type key struct{ agent, name string }

type Store struct {
	span   time.Duration
	mu     sync.Mutex
	series map[key][]Point // sorted by time
}

func NewStore(span time.Duration) *Store {
	return &Store{span: span, series: map[key][]Point{}}
}

// Add stores p and reports whether that changed the series: false for a rejected
// point and for a repeat of a stored one.
func (s *Store) Add(agent, name string, p Point, now time.Time) bool {
	p.T = p.T.Truncate(time.Second)
	if math.IsNaN(p.V) || math.IsInf(p.V, 0) || now.Sub(p.T) > s.span || p.T.Sub(now) > maxAhead {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	k := key{agent, name}
	pts := s.trim(k, now)
	i, found := slices.BinarySearchFunc(pts, p.T, func(q Point, t time.Time) int { return q.T.Compare(t) })
	if found && pts[i].V == p.V {
		s.series[k] = pts
		return false
	}
	if found {
		pts[i] = p
	} else {
		pts = slices.Insert(pts, i, p)
	}
	s.series[k] = pts
	return true
}

// Series returns a copy of the points still inside the span, oldest first.
func (s *Store) Series(agent, name string, now time.Time) []Point {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.trim(key{agent, name}, now))
}

func (s *Store) trim(k key, now time.Time) []Point {
	pts := s.series[k]
	i := 0
	for i < len(pts) && now.Sub(pts[i].T) > s.span {
		i++
	}
	if i == 0 {
		return pts
	}
	pts = pts[i:]
	if len(pts) == 0 {
		delete(s.series, k)
		return nil
	}
	s.series[k] = pts
	return pts
}

// Forget drops every series of an agent.
func (s *Store) Forget(agent string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k := range s.series {
		if k.agent == agent {
			delete(s.series, k)
		}
	}
}
