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

	viyv1 "viy/gen/viy/v1"
	"viy/internal/aggregator/metrics"
)

// OfflineAfter is how long an agent may stay silent and still count as online.
const OfflineAfter = 15 * time.Second

type AgentStatus struct {
	Name, Hostname, OS, Version string
	Modules                     []string
	Online                      bool
	LastSeen                    time.Time
}

type Update struct {
	Agent, Name string
	Point       metrics.Point
}

// Lookup resolves an agent token to its name.
type Lookup func(ctx context.Context, token string) (name string, ok bool, err error)

type Hub struct {
	viyv1.UnimplementedAgentServiceServer

	store  *metrics.Store
	lookup Lookup
	now    func() time.Time

	mu     sync.Mutex
	agents map[string]*AgentStatus
	subs   map[chan Update]struct{}
	// streams holds a channel per live stream, closed to revoke it.
	streams map[string]map[chan struct{}]struct{}
}

func New(store *metrics.Store, lookup Lookup, names []string, now func() time.Time) *Hub {
	h := &Hub{store: store, lookup: lookup, now: now,
		agents: map[string]*AgentStatus{}, subs: map[chan Update]struct{}{},
		streams: map[string]map[chan struct{}]struct{}{}}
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
	for revoked := range h.streams[name] {
		close(revoked)
	}
	delete(h.streams, name)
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
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b AgentStatus) int { return strings.Compare(a.Name, b.Name) })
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
	revoked := h.register(name)
	defer h.unregister(name, revoked)
	// Checked again now that Remove can reach this stream: a revocation in between is not missed.
	if again, err := h.resolve(s.Context(), token); err != nil || again != name {
		return cmp.Or(err, errUnknownToken)
	}
	// Recv cannot be interrupted; returning from this handler is what ends the stream.
	done := make(chan error, 1)
	go func() { done <- h.serve(s, name, revoked) }()
	select {
	case err := <-done:
		return err
	case <-revoked:
		return errUnknownToken
	}
}

func (h *Hub) serve(s grpc.BidiStreamingServer[viyv1.AgentMessage, viyv1.ServerMessage], name string, revoked chan struct{}) error {
	first, err := s.Recv()
	if err != nil {
		return err
	}
	hello := first.GetHello()
	if hello == nil {
		return status.Error(codes.InvalidArgument, "first message must be hello")
	}
	// Sample times are shifted into the aggregator clock, in whole seconds so network delay never moves them.
	offset := h.now().Sub(time.UnixMilli(hello.UnixMs)).Round(time.Second)
	if !h.touch(name, revoked, func(a *AgentStatus) {
		a.Hostname, a.OS, a.Version, a.Modules = hello.Hostname, hello.Os, hello.Version, hello.Modules
	}) {
		return errUnknownToken
	}
	if err := s.Send(&viyv1.ServerMessage{Msg: &viyv1.ServerMessage_Welcome{Welcome: &viyv1.Welcome{AgentName: name}}}); err != nil {
		return err
	}
	for {
		m, err := s.Recv()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if !h.touch(name, revoked, nil) {
			return errUnknownToken
		}
		b := m.GetBatch()
		if b == nil {
			continue
		}
		if !h.ingest(name, revoked, b.Samples, offset) {
			return errUnknownToken
		}
		if err := s.Send(&viyv1.ServerMessage{Msg: &viyv1.ServerMessage_Ack{Ack: &viyv1.Ack{Seq: b.Seq}}}); err != nil {
			return err
		}
	}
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

func (h *Hub) register(name string) chan struct{} {
	h.mu.Lock()
	defer h.mu.Unlock()
	revoked := make(chan struct{})
	if h.streams[name] == nil {
		h.streams[name] = map[chan struct{}]struct{}{}
	}
	h.streams[name][revoked] = struct{}{}
	return revoked
}

func (h *Hub) unregister(name string, revoked chan struct{}) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.streams[name], revoked)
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
func (h *Hub) ingest(agent string, revoked chan struct{}, samples []*viyv1.Sample, offset time.Duration) bool {
	now := h.now()
	h.mu.Lock()
	defer h.mu.Unlock()
	if isClosed(revoked) {
		return false
	}
	for _, s := range samples {
		p := metrics.Point{T: time.UnixMilli(s.UnixMs).Add(offset).UTC().Truncate(time.Second), V: s.Value}
		if !h.store.Add(agent, s.Name, p, now) {
			continue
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
