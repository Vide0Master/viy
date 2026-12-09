// Package hub is the aggregator side of the agent stream.
package hub

import (
	"cmp"
	"context"
	"errors"
	"io"
	"log"
	"slices"
	"strings"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	viyv1 "github.com/Vide0Master/viy/gen/viy/v1"
	"github.com/Vide0Master/viy/internal/aggregator/metrics"
)

// OfflineAfter is how long an agent may stay silent and still count as online.
const OfflineAfter = 15 * time.Second

type AgentStatus struct {
	Name, Hostname, OS, Version string
	Modules                     []string
	Containers                  []string // what the agent sees in Docker, as it last said
	Online                      bool
	LastSeen                    time.Time
	IP                          string    // where it last connected from
	BlockedUntil                time.Time // set while a flooding key is put aside
	Refused                     string    // another address than the key is bound to
	RefusedAt                   time.Time
	// What the agent says it runs with; nil from agents that do not say.
	Settings      *viyv1.Settings `json:"-"`
	SettingsError string          `json:"-"`
}

type Update struct {
	Agent, Name string
	Point       metrics.Point
}

// Lookup resolves an agent token to its name.
type Lookup func(ctx context.Context, token string) (name string, ok bool, err error)

// Monitor knows what agents have to check and takes what they find.
type Monitor interface {
	Specs(agent string) []*viyv1.CheckSpec
	Report(agent string, results []*viyv1.CheckResult, offset time.Duration)
}

type live struct {
	revoked chan struct{} // closed to end the stream
	refresh chan struct{} // signalled when the check list changed
}

type Hub struct {
	viyv1.UnimplementedAgentServiceServer

	store   *metrics.Store
	lookup  Lookup
	now     func() time.Time
	monitor Monitor // nil hands out no checks
	// Record, if set before agents connect, takes every new metric.
	Record func(agent, name string, at time.Time, v float64)
	// Dictated, if set before agents connect, gives what the administrator set for an agent; nil is nothing.
	Dictated func(ctx context.Context, agent string) *viyv1.Settings
	// Address, if set before agents connect, gives the one address a key is bound to; "" is any.
	Address func(ctx context.Context, agent string) (string, error)
	// Burst is how many messages a key may send at once.
	Burst float64

	mu      sync.Mutex
	agents  map[string]*AgentStatus
	subs    map[chan Update]struct{}
	streams map[string]map[live]struct{}
	buckets map[string]bucket
}

func New(store *metrics.Store, lookup Lookup, names []string, now func() time.Time, monitor Monitor) *Hub {
	h := &Hub{store: store, lookup: lookup, now: now, monitor: monitor,
		agents: map[string]*AgentStatus{}, subs: map[chan Update]struct{}{},
		streams: map[string]map[live]struct{}{}, buckets: map[string]bucket{}, Burst: burst}
	for _, name := range names {
		h.Add(name)
	}
	return h
}

// Add makes an agent visible before it ever connects.
func (h *Hub) Add(name string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.agent(name)
}

// Remove forgets an agent and ends its streams. Nothing of theirs is ingested afterwards.
func (h *Hub) Remove(name string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.kick(name)
	delete(h.buckets, name)
	delete(h.agents, name)
	h.store.Forget(name)
}

func (h *Hub) agent(name string) *AgentStatus {
	a := h.agents[name]
	if a == nil {
		a = &AgentStatus{Name: name}
		h.agents[name] = a
	}
	return a
}

// Agents lists every configured agent, sorted by name.
func (h *Hub) Agents() []AgentStatus {
	now := h.now()
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]AgentStatus, 0, len(h.agents))
	for _, a := range h.agents {
		s := *a
		// A closed stream changes nothing by itself: only silence does.
		s.Online = !s.LastSeen.IsZero() && now.Sub(s.LastSeen) < OfflineAfter
		if !s.BlockedUntil.After(now) {
			s.BlockedUntil = time.Time{}
		}
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b AgentStatus) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// Reported is what is known about one agent.
func (h *Hub) Reported(name string) (AgentStatus, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	a := h.agents[name]
	if a == nil {
		return AgentStatus{}, false
	}
	return *a, true
}

// Refresh sends every connected agent its current check list and settings.
func (h *Hub) Refresh() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, streams := range h.streams {
		for s := range streams {
			select {
			case s.refresh <- struct{}{}:
			default: // one is pending already
			}
		}
	}
}

// Capable names the agents that are online and said they run checks.
func (h *Hub) Capable() map[string]bool {
	out := map[string]bool{}
	for _, a := range h.Agents() {
		if a.Online && slices.Contains(a.Modules, "checks") {
			out[a.Name] = true
		}
	}
	return out
}

// Subscribe returns live updates. A subscriber that falls behind loses them.
func (h *Hub) Subscribe() (<-chan Update, func()) {
	ch := make(chan Update, 256)
	h.mu.Lock()
	defer h.mu.Unlock()
	h.subs[ch] = struct{}{}
	return ch, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		delete(h.subs, ch)
	}
}

var errUnknownToken = status.Error(codes.Unauthenticated, "unknown agent token")

func (h *Hub) Connect(s grpc.BidiStreamingServer[viyv1.AgentMessage, viyv1.ServerMessage]) error {
	md, _ := metadata.FromIncomingContext(s.Context())
	var token string
	if v := md.Get("authorization"); len(v) == 1 {
		token, _ = strings.CutPrefix(v[0], "Bearer ")
	}
	name, err := h.resolve(s.Context(), token)
	if err != nil {
		return err
	}
	if err := h.admit(s.Context(), name); err != nil {
		return err
	}
	stream := h.register(name)
	defer h.unregister(name, stream)
	// Checked again now that Remove can reach this stream: a revocation in between is not missed.
	if again, err := h.resolve(s.Context(), token); err != nil || again != name {
		return cmp.Or(err, errUnknownToken)
	}
	// Neither Recv nor Send can be interrupted; returning from this handler is what ends the stream.
	done := make(chan error, 1)
	go func() { done <- h.serve(s, name, stream) }()
	select {
	case err := <-done:
		return err
	case <-stream.revoked:
		if h.blocked(name) {
			return errFlood
		}
		return errUnknownToken
	}
}

// serve is the only sender on the stream; a second goroutine receives.
func (h *Hub) serve(s grpc.BidiStreamingServer[viyv1.AgentMessage, viyv1.ServerMessage], name string, stream live) error {
	first, err := s.Recv()
	if err != nil {
		return err
	}
	hello := first.GetHello()
	if hello == nil {
		return status.Error(codes.InvalidArgument, "first message must be hello")
	}
	hello.Hostname, hello.Os, hello.Version = cut(hello.Hostname, 253), cut(hello.Os, 32), cut(hello.Version, 100)
	hello.Modules = cutModules(hello.Modules)
	cutState(hello.State)
	// Sample times are shifted into the aggregator clock, in whole seconds so network delay never moves them.
	offset := h.now().Sub(time.UnixMilli(hello.UnixMs)).Round(time.Second)
	if !h.touch(name, stream.revoked, func(a *AgentStatus) {
		a.Hostname, a.OS, a.Version, a.Modules = hello.Hostname, hello.Os, hello.Version, hello.Modules
		a.Settings, a.SettingsError, a.Containers = hello.State.GetSettings(), hello.State.GetError(), hello.State.GetContainers()
	}) {
		return errUnknownToken
	}
	if err := s.Send(&viyv1.ServerMessage{Msg: &viyv1.ServerMessage_Welcome{Welcome: &viyv1.Welcome{AgentName: name}}}); err != nil {
		return err
	}
	if err := h.sendOrders(s, name); err != nil {
		return err
	}
	rate := h.rate(name)
	if !h.allow(name, rate) {
		return errFlood
	}

	type received struct {
		m   *viyv1.AgentMessage
		err error
	}
	in := make(chan received)
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		for {
			m, err := s.Recv()
			select {
			case in <- received{m, err}:
			case <-stop:
				return
			}
			if err != nil {
				return
			}
		}
	}()
	for {
		var r received
		select {
		case <-stream.revoked:
			return errUnknownToken
		case <-stream.refresh:
			rate = h.rate(name)
			if err := h.sendOrders(s, name); err != nil {
				return err
			}
			continue
		case r = <-in:
		}
		if errors.Is(r.err, io.EOF) {
			return nil
		}
		if r.err != nil {
			return r.err
		}
		if !h.allow(name, rate) {
			return errFlood
		}
		var update func(*AgentStatus)
		if state := r.m.GetSettingsState(); state != nil {
			cutState(state)
			update = func(a *AgentStatus) {
				a.Settings, a.SettingsError, a.Modules, a.Containers = state.Settings, state.Error, state.Modules, state.Containers
			}
		}
		if !h.touch(name, stream.revoked, update) {
			return errUnknownToken
		}
		b := r.m.GetBatch()
		if b == nil {
			continue
		}
		for _, res := range b.Results {
			res.Error = cut(res.Error, 200)
			if c := res.Container; c != nil {
				c.State = cut(c.State, 32)
			}
		}
		if !h.ingest(name, stream.revoked, b, offset) {
			return errUnknownToken
		}
		if err := s.Send(&viyv1.ServerMessage{Msg: &viyv1.ServerMessage_Ack{Ack: &viyv1.Ack{Seq: b.Seq}}}); err != nil {
			return err
		}
	}
}

// sendOrders sends what the agent has to do: its checks, and the settings set for it or that there are none.
func (h *Hub) sendOrders(s grpc.BidiStreamingServer[viyv1.AgentMessage, viyv1.ServerMessage], name string) error {
	if err := h.sendChecks(s, name); err != nil || h.Dictated == nil {
		return err
	}
	settings := h.Dictated(s.Context(), name)
	if settings == nil {
		settings = &viyv1.Settings{Released: true}
	}
	return s.Send(&viyv1.ServerMessage{Msg: &viyv1.ServerMessage_Settings{Settings: settings}})
}

func (h *Hub) sendChecks(s grpc.BidiStreamingServer[viyv1.AgentMessage, viyv1.ServerMessage], name string) error {
	if h.monitor == nil {
		return nil
	}
	list := &viyv1.CheckList{Checks: h.monitor.Specs(name)}
	return s.Send(&viyv1.ServerMessage{Msg: &viyv1.ServerMessage_CheckList{CheckList: list}})
}

func (h *Hub) resolve(ctx context.Context, token string) (string, error) {
	if token == "" {
		return "", errUnknownToken
	}
	name, ok, err := h.lookup(ctx, token)
	if err != nil {
		log.Printf("agent key lookup: %v", err)
		return "", status.Error(codes.Unavailable, "cannot check the agent key")
	}
	if !ok {
		return "", errUnknownToken
	}
	return name, nil
}

func (h *Hub) register(name string) live {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := live{make(chan struct{}), make(chan struct{}, 1)}
	if h.streams[name] == nil {
		h.streams[name] = map[live]struct{}{}
	}
	h.streams[name][s] = struct{}{}
	return s
}

func (h *Hub) unregister(name string, s live) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.streams[name], s)
}

func isClosed(c chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}

// touch records that the agent was heard from; false if the stream was revoked.
func (h *Hub) touch(name string, revoked chan struct{}, update func(*AgentStatus)) bool {
	now := h.now()
	h.mu.Lock()
	defer h.mu.Unlock()
	if isClosed(revoked) {
		return false
	}
	a := h.agent(name)
	a.LastSeen = now
	if update != nil {
		update(a)
	}
	return true
}

// ingest holds the lock Remove takes, so nothing slips in after a revocation.
func (h *Hub) ingest(agent string, revoked chan struct{}, b *viyv1.MetricBatch, offset time.Duration) bool {
	now := h.now()
	h.mu.Lock()
	defer h.mu.Unlock()
	if isClosed(revoked) {
		return false
	}
	if h.monitor != nil && len(b.Results) > 0 {
		h.monitor.Report(agent, b.Results, offset)
	}
	for _, s := range b.Samples {
		// An agent measures these and nothing else; a stolen key may not invent series.
		if !measured[s.Name] || s.Value < 0 || s.Value > 100 {
			continue
		}
		p := metrics.Point{T: time.UnixMilli(s.UnixMs).Add(offset).UTC().Truncate(time.Second), V: s.Value}
		if !h.store.Add(agent, s.Name, p, now) {
			continue
		}
		if h.Record != nil {
			h.Record(agent, s.Name, p.T, p.V)
		}
		for ch := range h.subs {
			select {
			case ch <- Update{Agent: agent, Name: s.Name, Point: p}:
			default:
			}
		}
	}
	return true
}
