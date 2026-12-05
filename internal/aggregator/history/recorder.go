// Package history keeps what checks and agents measured: seconds and minutes in
// memory, hours in the database.
package history

import (
	"context"
	"encoding/gob"
	"errors"
	"log"
	"math"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/Vide0Master/viy/internal/aggregator/db"
)

const (
	freshSpan  = 5 * time.Minute
	minuteSpan = time.Hour
	maxAhead   = 5 * time.Second
	maxPoints  = 360 // of a long range; more would not be seen
)

var ErrSpan = errors.New("unknown span")

var spans = map[string]time.Duration{
	"5m": freshSpan, "1h": minuteSpan, "24h": 24 * time.Hour,
	"7d": 7 * 24 * time.Hour, "30d": 30 * 24 * time.Hour, "90d": 90 * 24 * time.Hour,
}

// Point is what a graph draws. A point of failures only has no times.
type Point struct {
	T     int64   `json:"t"` // unix milliseconds
	Min   float64 `json:"min"`
	Avg   float64 `json:"avg"`
	Max   float64 `json:"max"`
	N     int     `json:"n"`
	Fails int     `json:"fails"`
}

func point(b db.Bucket) Point {
	p := Point{T: b.T * 1000, Min: b.Min, Max: b.Max, N: b.N, Fails: b.Fails}
	if b.N > 0 {
		p.Avg = b.Sum / float64(b.N)
	}
	return p
}

// Sample is one result of the fresh tier.
type Sample struct {
	At int64 // unix milliseconds
	V  float64
	OK bool
}

type series struct {
	Fresh   []Sample    // by time
	Minutes []db.Bucket // by time
}

type hour struct {
	series string
	at     int64
}

type Recorder struct {
	db  *db.DB
	now func() time.Time

	mu      sync.Mutex
	memory  map[string]*series
	pending map[hour]db.Bucket // what the database has not been told yet
	days    int                // how long hours are kept
}

func New(d *db.DB, now func() time.Time) *Recorder {
	r := &Recorder{db: d, now: now, memory: map[string]*series{}, pending: map[hour]db.Bucket{}, days: 90}
	if h, err := d.History(context.Background()); err == nil {
		r.days = h.Days
	}
	return r
}

// Add takes one result. Old ones, replayed by an agent that was offline, still
// reach the tiers that cover their time.
func (r *Recorder) Add(name string, at time.Time, v float64, ok bool) {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	age := r.now().Sub(at)
	if age < -maxAhead || age > time.Duration(r.days)*24*time.Hour {
		return
	}
	k := hour{name, at.Unix() / 3600 * 3600}
	b := r.pending[k]
	b.T = k.at
	b.Add(v, ok)
	r.pending[k] = b
	if age > minuteSpan {
		return
	}
	s := r.memory[name]
	if s == nil {
		s = &series{}
		r.memory[name] = s
	}
	minute := at.Unix() / 60 * 60
	i, found := slices.BinarySearchFunc(s.Minutes, minute, func(b db.Bucket, t int64) int { return int(b.T - t) })
	if !found {
		s.Minutes = slices.Insert(s.Minutes, i, db.Bucket{T: minute})
	}
	s.Minutes[i].Add(v, ok)
	if age <= freshSpan {
		ms := at.UnixMilli()
		i, _ := slices.BinarySearchFunc(s.Fresh, ms, func(x Sample, t int64) int { return int(x.At - t) })
		s.Fresh = slices.Insert(s.Fresh, i, Sample{ms, v, ok})
	}
	r.trim(name, s)
}

func (r *Recorder) trim(name string, s *series) {
	now := r.now()
	fresh, minutes := now.Add(-freshSpan).UnixMilli(), now.Add(-minuteSpan).Unix()
	s.Fresh = s.Fresh[count(s.Fresh, func(x Sample) bool { return x.At < fresh }):]
	s.Minutes = s.Minutes[count(s.Minutes, func(b db.Bucket) bool { return b.T+60 <= minutes }):]
	if len(s.Fresh) == 0 && len(s.Minutes) == 0 {
		delete(r.memory, name)
	}
}

// count is how many leading elements are old.
func count[T any](list []T, old func(T) bool) int {
	i := 0
	for i < len(list) && old(list[i]) {
		i++
	}
	return i
}

// Range returns the points of the last span, oldest first. Gaps stay gaps.
func (r *Recorder) Range(ctx context.Context, name, span string) ([]Point, error) {
	length, ok := spans[span]
	if !ok {
		return nil, ErrSpan
	}
	out := []Point{}
	// One lock for the database and what it lacks, or a flush between the two would lose or double an hour.
	r.mu.Lock()
	defer r.mu.Unlock()
	if length <= minuteSpan {
		s := r.memory[name]
		if s == nil {
			return out, nil
		}
		r.trim(name, s)
		if length == freshSpan {
			for _, x := range s.Fresh {
				b := db.Bucket{}
				b.Add(x.V, x.OK)
				p := point(b)
				p.T = x.At
				out = append(out, p)
			}
			return out, nil
		}
		for _, b := range s.Minutes {
			out = append(out, point(b))
		}
		return out, nil
	}
	since := r.now().Add(-length).Unix() / 3600 * 3600
	hours, err := r.db.Hours(ctx, name, since)
	if err != nil {
		return nil, err
	}
	byHour := map[int64]db.Bucket{}
	for _, b := range hours {
		byHour[b.T] = b
	}
	for k, add := range r.pending {
		if k.series == name && k.at >= since {
			b := byHour[k.at]
			b.T = k.at
			b.Merge(add)
			byHour[k.at] = b
		}
	}
	// Long ranges are drawn in stretches of several hours.
	step := max(int64(1), int64(length/time.Hour)/maxPoints) * 3600
	grouped := map[int64]db.Bucket{}
	for t, b := range byHour {
		start := t / step * step
		g := grouped[start]
		g.T = start
		g.Merge(b)
		grouped[start] = g
	}
	for _, b := range grouped {
		out = append(out, point(b))
	}
	slices.SortFunc(out, func(a, b Point) int { return int(a.T - b.T) })
	return out, nil
}

// Flush hands the database what is new.
func (r *Recorder) Flush(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	byTime := map[int64]map[string]db.Bucket{}
	for k, b := range r.pending {
		if byTime[k.at] == nil {
			byTime[k.at] = map[string]db.Bucket{}
		}
		byTime[k.at][k.series] = b
	}
	// An hour at a time: what was written is forgotten, the rest is tried again.
	for at, add := range byTime {
		if err := r.db.AddHours(ctx, add); err != nil {
			return err
		}
		for name := range add {
			delete(r.pending, hour{name, at})
		}
	}
	return nil
}

// tidy forgets what has aged out, also of series that stopped reporting.
func (r *Recorder) tidy(ctx context.Context) error {
	h, err := r.db.History(ctx)
	if err != nil {
		return err
	}
	r.mu.Lock()
	r.days = h.Days
	for name, s := range r.memory {
		r.trim(name, s)
	}
	r.mu.Unlock()
	return r.db.Prune(ctx, r.now().Add(-time.Duration(h.Days)*24*time.Hour).Unix())
}

// Run writes every minute and prunes every hour until ctx ends. Each minute also
// records that the aggregator is alive.
func (r *Recorder) Run(ctx context.Context) {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for i := 0; ; i++ {
		if i%60 == 0 {
			if err := r.tidy(ctx); err != nil && ctx.Err() == nil {
				log.Printf("history: %v", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		if err := errors.Join(r.Flush(ctx), r.db.SetAlive(ctx, r.now().Unix())); err != nil && ctx.Err() == nil {
			log.Printf("history: %v", err)
		}
	}
}

// Close flushes the hours and writes the memory tiers to path for the next start.
func (r *Recorder) Close(ctx context.Context, path string) error {
	err := errors.Join(r.Flush(ctx), r.db.SetAlive(ctx, r.now().Unix()))
	r.mu.Lock()
	defer r.mu.Unlock()
	f, createErr := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if createErr != nil {
		return errors.Join(err, createErr)
	}
	return errors.Join(err, gob.NewEncoder(f).Encode(r.memory), f.Close())
}

// Load takes the memory tiers a clean stop left at path, and removes the file.
func (r *Recorder) Load(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer func() {
		_ = f.Close()
		_ = os.Remove(path)
	}()
	memory := map[string]*series{}
	if err := gob.NewDecoder(f).Decode(&memory); err != nil {
		log.Printf("history: %s is unreadable, starting empty: %v", path, err)
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.memory = memory
	for name, s := range r.memory {
		r.trim(name, s)
	}
}
