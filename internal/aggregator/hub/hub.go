// Package hub is the aggregator side of the agent stream.
package hub

import (
	"context"
	"errors"
	"io"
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

type Hub struct {
	viyv1.UnimplementedAgentServiceServer

	store  *metrics.Store
	tokens map[string]string // token -> agent name
	now    func() time.Time

	mu     sync.Mutex
	agents map[string]*AgentStatus
	subs   map[chan Update]struct{}
}

func New(store *metrics.Store, tokens map[string]string, now func() time.Time) *Hub {
	h := &Hub{store: store, tokens: tokens, now: now,
		agents: map[string]*AgentStatus{}, subs: map[chan Update]struct{}{}}
	for _, name := range tokens {
		h.agents[name] = &AgentStatus{Name: name}
	}
	return h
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

func (h *Hub) Connect(s grpc.BidiStreamingServer[viyv1.AgentMessage, viyv1.ServerMessage]) error {
	name, err := h.authenticate(s.Context())
	if err != nil {
		return err
	}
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
	h.touch(name, func(a *AgentStatus) {
		a.Hostname, a.OS, a.Version, a.Modules = hello.Hostname, hello.Os, hello.Version, hello.Modules
	})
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
		h.touch(name, nil)
		b := m.GetBatch()
		if b == nil {
			continue
		}
		h.ingest(name, b.Samples, offset)
		if err := s.Send(&viyv1.ServerMessage{Msg: &viyv1.ServerMessage_Ack{Ack: &viyv1.Ack{Seq: b.Seq}}}); err != nil {
			return err
		}
	}
}

func (h *Hub) authenticate(ctx context.Context) (string, error) {
	md, _ := metadata.FromIncomingContext(ctx)
	if v := md.Get("authorization"); len(v) == 1 {
		if token, ok := strings.CutPrefix(v[0], "Bearer "); ok {
			if name, known := h.tokens[token]; known {
				return name, nil
			}
		}
	}
	return "", status.Error(codes.Unauthenticated, "unknown agent token")
}

func (h *Hub) touch(name string, update func(*AgentStatus)) {
	now := h.now()
	h.mu.Lock()
	defer h.mu.Unlock()
	a := h.agents[name]
	a.LastSeen = now
	if update != nil {
		update(a)
	}
}

func (h *Hub) ingest(agent string, samples []*viyv1.Sample, offset time.Duration) {
	now := h.now()
	for _, s := range samples {
		p := metrics.Point{T: time.UnixMilli(s.UnixMs).Add(offset).UTC().Truncate(time.Second), V: s.Value}
		if h.store.Add(agent, s.Name, p, now) {
			h.publish(Update{Agent: agent, Name: s.Name, Point: p})
		}
	}
}

func (h *Hub) publish(u Update) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs {
		select {
		case ch <- u:
		default:
		}
	}
}
