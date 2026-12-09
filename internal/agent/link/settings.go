package link

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"os"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"google.golang.org/protobuf/proto"

	viyv1 "github.com/Vide0Master/viy/gen/viy/v1"
	"github.com/Vide0Master/viy/internal/agent/checks"
	"github.com/Vide0Master/viy/internal/agent/config"
)

var watchEvery = 2 * time.Second // how often the file is looked at; shortened in tests

var listEvery = 30 * time.Second // how often the containers are listed; shortened in tests

// runner holds the settings in force and the work that follows from them.
type runner struct {
	ctx     context.Context
	collect Collector
	buf     *Buffer
	sched   *checks.Scheduler
	docker  atomic.Pointer[checks.Docker]
	changed chan struct{} // there is a new state to report
	redial  chan struct{} // the address or key changed: the session must end

	mu         sync.Mutex
	cfg        config.Config // in force
	written    config.Config // what the file holds
	file       []byte        // the file as last seen
	dictated   *viyv1.Settings
	asked      bool            // the aggregator has had a say it has not taken back
	target     *viyv1.Settings // an address still to be proven
	trying     bool
	problem    string
	containers []string // what Docker shows, as last read
	list       []*viyv1.CheckSpec
	stopGather func()
	stopWatch  func()
	jobs       sync.WaitGroup
}

func signal(c chan struct{}) {
	select {
	case c <- struct{}{}:
	default: // one is pending already
	}
}

func newRunner(ctx context.Context, cfg config.Config, collect Collector, buf *Buffer) *runner {
	r := &runner{ctx: ctx, collect: collect, buf: buf, changed: make(chan struct{}, 1), redial: make(chan struct{}, 1), written: cfg}
	r.sched = checks.New(ctx, func(ctx context.Context, spec *viyv1.CheckSpec) *viyv1.CheckResult {
		return checks.Prober{Docker: r.docker.Load()}.Probe(ctx, spec)
	}, buf.PushResult, now)
	if cfg.Path != "" {
		r.file, _ = os.ReadFile(cfg.Path)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.apply(cfg)
	if cfg.Path != "" {
		r.jobs.Go(r.watchFile)
	}
	return r
}

// close ends everything the runner started; its context must be done.
func (r *runner) close() {
	r.jobs.Wait()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopGather != nil {
		r.stopGather()
	}
	if r.stopWatch != nil {
		r.stopWatch()
	}
	r.sched.Close()
}

// background runs work until the returned function is called, which waits for it.
func (r *runner) background(work func(context.Context)) (stop func()) {
	ctx, cancel := context.WithCancel(r.ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		work(ctx)
	}()
	return func() { cancel(); <-done }
}

// apply puts next in force, restarting only what it changes; mu is held.
func (r *runner) apply(next config.Config) {
	old, first := r.cfg, r.cfg.Server == ""
	r.cfg = next
	if first || old.Host.Enabled != next.Host.Enabled || old.Interval != next.Interval {
		if r.stopGather != nil {
			r.stopGather()
			r.stopGather = nil
		}
		if next.Host.Enabled {
			r.stopGather = r.background(func(ctx context.Context) { gather(ctx, next.Interval, r.collect, r.buf) })
		}
	}
	reads := next.Checks.Enabled && next.Docker.Enabled
	if first || reads != (old.Checks.Enabled && old.Docker.Enabled) || old.Docker.Socket != next.Docker.Socket {
		if r.stopWatch != nil {
			r.stopWatch()
			r.stopWatch = nil
		}
		r.docker.Store(nil)
		r.setContainers(nil)
		if reads {
			d := checks.NewDocker(next.Docker.Socket)
			r.docker.Store(d)
			r.stopWatch = r.background(func(ctx context.Context) {
				go r.listContainers(ctx, d)
				d.Watch(ctx, r.sched.Poke)
			})
		}
	}
	r.sched.Set(wanted(next, r.list))
}

// wanted is what this agent agrees to run of the aggregator's list.
func wanted(c config.Config, list []*viyv1.CheckSpec) []*viyv1.CheckSpec {
	if !c.Checks.Enabled {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(list), func(s *viyv1.CheckSpec) bool {
		return s.Type == "docker" && slices.Contains(c.Docker.Exclude, s.Target)
	})
}

func (r *runner) setChecks(list []*viyv1.CheckSpec) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.list = list
	r.sched.Set(wanted(r.cfg, list))
}

func (r *runner) config() config.Config {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.cfg
}

// state is what the aggregator is told about these settings.
func (r *runner) state() *viyv1.SettingsState {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := describe(r.cfg, r.problem)
	s.Containers = slices.Clone(r.containers)
	return s
}

// setContainers keeps the list and tells the aggregator when it changed; mu is held.
func (r *runner) setContainers(list []string) {
	if slices.Equal(r.containers, list) {
		return
	}
	r.containers = list
	signal(r.changed)
}

// listContainers reads the names now and then; shortcut: a container made meanwhile shows up after listEvery.
func (r *runner) listContainers(ctx context.Context, d *checks.Docker) {
	for {
		names, err := d.Names(ctx)
		if err != nil {
			names = nil
		}
		if ctx.Err() != nil {
			return
		}
		r.mu.Lock()
		r.setContainers(names)
		r.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-time.After(listEvery):
		}
	}
}

func describe(c config.Config, problem string) *viyv1.SettingsState {
	s := &viyv1.SettingsState{Error: problem, Settings: &viyv1.Settings{
		Server: c.Server, Fingerprint: c.Fingerprint, IntervalS: uint32(c.Interval / time.Second),
		Host: c.Host.Enabled, Checks: c.Checks.Enabled, Docker: c.Docker.Enabled, DockerExclude: c.Docker.Exclude,
	}}
	if c.Host.Enabled {
		s.Modules = append(s.Modules, "host")
	}
	if c.Checks.Enabled {
		s.Modules = append(s.Modules, "checks")
	}
	return s
}

// overlay lays everything but the address, which has to be proven first.
func overlay(c config.Config, s *viyv1.Settings) config.Config {
	if s.IntervalS > 0 {
		c.Interval = time.Duration(s.IntervalS) * time.Second
	}
	c.Host.Enabled, c.Checks.Enabled, c.Docker.Enabled = s.Host, s.Checks, s.Docker
	c.Docker.Exclude = nil
	if len(s.DockerExclude) > 0 {
		c.Docker.Exclude = slices.Clone(s.DockerExclude)
	}
	return c
}

// report runs change and signals when it altered what the aggregator knows; mu is held.
func (r *runner) report(change func()) {
	before := describe(r.cfg, r.problem)
	change()
	if !proto.Equal(before, describe(r.cfg, r.problem)) {
		signal(r.changed)
	}
}

// dictate obeys the aggregator.
func (r *runner) dictate(s *viyv1.Settings) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if s.Released {
		r.takeBack()
		return
	}
	r.report(func() {
		r.dictated, r.asked = s, true
		r.apply(overlay(r.cfg, s))
		r.problem = ""
		r.save()
		r.target = nil
		if s.Server != "" && (s.Server != r.cfg.Server || s.Fingerprint != r.cfg.Fingerprint) {
			r.target = s
			if !r.trying {
				r.trying = true
				r.jobs.Go(r.prove)
			}
		}
	})
}

// release ends the aggregator's say: until it speaks again, the file rules.
func (r *runner) release() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.dictated = nil
}

// takeBack forgets what the aggregator asked, a move not yet made and the
// complaints about it included; mu is held.
func (r *runner) takeBack() {
	if r.asked {
		r.report(func() { r.dictated, r.target, r.asked, r.problem = nil, nil, false, "" })
	}
}

// prove moves to a dictated address only after a connection to it has worked, so
// a mistake in the admin cannot strand the agent.
func (r *runner) prove() {
	for {
		r.mu.Lock()
		target, next := r.target, r.cfg
		if target == nil || r.ctx.Err() != nil {
			r.trying = false
			r.mu.Unlock()
			return
		}
		r.mu.Unlock()
		next.Server, next.Fingerprint = target.Server, target.Fingerprint
		err := try(r.ctx, next, describe(next, ""))
		r.mu.Lock()
		// Something else was asked meanwhile: the answer is about an old wish.
		if r.target == target && r.ctx.Err() == nil {
			r.target = nil
			r.report(func() {
				if err != nil {
					r.problem = fmt.Sprintf("cannot connect to %s: %v", target.Server, err)
					log.Printf("settings: %s", r.problem)
					return
				}
				moved := r.cfg
				moved.Server, moved.Fingerprint = target.Server, target.Fingerprint
				r.apply(moved)
				r.save()
				signal(r.redial)
			})
		}
		r.mu.Unlock()
	}
}

// save writes the settings in force, if the file holds others; mu is held.
func (r *runner) save() {
	if r.cfg.Path == "" || reflect.DeepEqual(r.cfg, r.written) {
		return
	}
	err := config.Save(r.cfg)
	if err != nil {
		r.problem = fmt.Sprintf("cannot write %s: %v", r.cfg.Path, err)
		log.Printf("settings: %s", r.problem)
		return
	}
	r.written = r.cfg
	r.file, _ = config.Marshal(r.cfg)
}

func (r *runner) watchFile() {
	tick := time.NewTicker(watchEvery)
	defer tick.Stop()
	for {
		select {
		case <-r.ctx.Done():
			return
		case <-tick.C:
			r.reload()
		}
	}
}

// reload takes in an edit made by hand. While the aggregator dictates, its
// settings are put back; the key is the owner's either way.
func (r *runner) reload() {
	r.mu.Lock()
	defer r.mu.Unlock()
	data, err := os.ReadFile(r.cfg.Path)
	// A missing file is an editor in the middle of saving, or nothing to obey.
	if err != nil || bytes.Equal(data, r.file) {
		return
	}
	r.file = data
	r.report(func() {
		blank := config.Config{Path: r.cfg.Path, Interval: time.Second}
		blank.Host.Enabled, blank.Checks.Enabled, blank.Docker.Socket = true, true, "/var/run/docker.sock"
		next, err := config.Parse(blank, data)
		if err != nil {
			r.problem = err.Error()
			log.Printf("settings: %s", r.problem)
			return
		}
		r.problem, r.written = "", next
		if r.dictated != nil {
			next = overlay(next, r.dictated)
			next.Server, next.Fingerprint = r.cfg.Server, r.cfg.Fingerprint
		}
		redial := next.Server != r.cfg.Server || next.Fingerprint != r.cfg.Fingerprint || next.Token != r.cfg.Token
		r.apply(next)
		r.save()
		log.Printf("settings: read %s", next.Path)
		if redial {
			signal(r.redial)
		}
	})
}
