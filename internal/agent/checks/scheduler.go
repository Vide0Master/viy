package checks

import (
	"context"
	"math/rand/v2"
	"sync"
	"time"

	viyv1 "github.com/Vide0Master/viy/gen/viy/v1"
)

const maxAtOnce = 64

type Scheduler struct {
	ctx    context.Context
	cancel context.CancelFunc
	probe  func(context.Context, *viyv1.CheckSpec) *viyv1.CheckResult
	sink   func(*viyv1.CheckResult)
	now    func() time.Time
	unit   time.Duration // one second of a spec's interval; shortened in tests
	slots  chan struct{}
	wg     sync.WaitGroup

	// mu is held while a result is handed over, so a removed check cannot slip one in.
	mu   sync.Mutex
	jobs map[int64]job
}

type job struct {
	revision int64
	cancel   context.CancelFunc
}

// New makes a scheduler with nothing to do. sink must not call back into it.
func New(ctx context.Context, probe func(context.Context, *viyv1.CheckSpec) *viyv1.CheckResult,
	sink func(*viyv1.CheckResult), now func() time.Time) *Scheduler {
	ctx, cancel := context.WithCancel(ctx)
	return &Scheduler{ctx: ctx, cancel: cancel, probe: probe, sink: sink, now: now, unit: time.Second,
		slots: make(chan struct{}, maxAtOnce), jobs: map[int64]job{}}
}

// Set replaces the list of checks. Those with the same id and revision carry on.
func (s *Scheduler) Set(list []*viyv1.CheckSpec) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ctx.Err() != nil {
		return
	}
	next := map[int64]job{}
	for _, spec := range list {
		if _, twice := next[spec.Id]; twice {
			continue
		}
		if old, ok := s.jobs[spec.Id]; ok && old.revision == spec.Revision {
			next[spec.Id] = old
			delete(s.jobs, spec.Id)
			continue
		}
		ctx, cancel := context.WithCancel(s.ctx)
		next[spec.Id] = job{spec.Revision, cancel}
		s.wg.Add(1)
		go s.run(ctx, spec)
	}
	for _, gone := range s.jobs {
		gone.cancel()
	}
	s.jobs = next
}

// Close stops every check and waits for the running ones.
func (s *Scheduler) Close() {
	s.mu.Lock()
	s.cancel()
	s.mu.Unlock()
	s.wg.Wait()
}

// run is the only goroutine of its check, so its runs never overlap.
func (s *Scheduler) run(ctx context.Context, spec *viyv1.CheckSpec) {
	defer s.wg.Done()
	every := time.Duration(max(spec.IntervalS, 1)) * s.unit
	// A short random delay keeps a long list from starting all at once.
	wait := rand.N(min(every, s.unit, time.Second))
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		select {
		case <-ctx.Done():
			return
		case s.slots <- struct{}{}:
		}
		start := time.Now()
		r := s.probe(ctx, spec)
		<-s.slots
		r.Id, r.Revision, r.UnixMs = spec.Id, spec.Revision, s.now().UnixMilli()
		s.deliver(ctx, r)
		wait = max(every-time.Since(start), 0)
	}
}

func (s *Scheduler) deliver(ctx context.Context, r *viyv1.CheckResult) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Err() == nil {
		s.sink(r)
	}
}
