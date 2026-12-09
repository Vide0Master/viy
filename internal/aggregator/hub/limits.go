package hub

// What a stolen agent key can do is bounded here.

import (
	"context"
	"log"
	"net"
	"net/netip"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"

	viyv1 "github.com/Vide0Master/viy/gen/viy/v1"
)

const (
	// Twice what an agent keeps while it cannot connect, so catching up never counts.
	burst    = 15000
	margin   = 10 // times the expected rate
	blockFor = 10 * time.Minute
)

var measured = map[string]bool{"host.cpu.percent": true, "host.mem.percent": true, "host.disk.percent": true}

var (
	errFlood   = status.Error(codes.ResourceExhausted, "too many messages; this key is put aside for a while")
	errAddress = status.Error(codes.PermissionDenied, "this key is bound to another address")
)

// An agent's words are shown to people, so none of them is endless.
func cut(s string, runes int) string {
	n := 0
	for i := range s {
		if n == runes {
			return s[:i]
		}
		n++
	}
	return s
}

func cutModules(list []string) []string {
	list = list[:min(len(list), 8)]
	for i := range list {
		list[i] = cut(list[i], 32)
	}
	return list
}

func cutState(state *viyv1.SettingsState) {
	if state == nil {
		return
	}
	state.Error, state.Modules = cut(state.Error, 500), cutModules(state.Modules)
	state.Containers = state.Containers[:min(len(state.Containers), 500)]
	for i := range state.Containers {
		state.Containers[i] = cut(state.Containers[i], 128)
	}
	if s := state.Settings; s != nil {
		s.Server, s.Fingerprint = cut(s.Server, 260), cut(s.Fingerprint, 100)
		s.DockerExclude = s.DockerExclude[:min(len(s.DockerExclude), 100)]
		for i := range s.DockerExclude {
			s.DockerExclude[i] = cut(s.DockerExclude[i], 128)
		}
	}
}

type bucket struct {
	left float64
	at   time.Time
}

// rate is how many messages a second an agent may send in the long run: metrics
// every second and a heartbeat at most, and a result per check, with a margin.
func (h *Hub) rate(name string) float64 {
	expected := 1.2
	if h.monitor != nil {
		for _, c := range h.monitor.Specs(name) {
			expected += 1 / float64(max(c.IntervalS, 1))
		}
	}
	return expected * margin
}

// allow counts one message; false has put the key aside.
func (h *Hub) allow(name string, rate float64) bool {
	now := h.now()
	h.mu.Lock()
	defer h.mu.Unlock()
	a := h.agents[name]
	if a == nil || a.BlockedUntil.After(now) {
		return false
	}
	b, ok := h.buckets[name]
	if !ok {
		b = bucket{h.Burst, now}
	}
	b.left = min(h.Burst, b.left+max(now.Sub(b.at).Seconds(), 0)*rate) - 1
	b.at = now
	if b.left >= 0 {
		h.buckets[name] = b
		return true
	}
	log.Printf("agent %s sends far more than its settings call for: put aside for %s", name, blockFor)
	a.BlockedUntil = now.Add(blockFor)
	delete(h.buckets, name)
	h.kick(name)
	return false
}

func (h *Hub) blocked(name string) bool {
	now := h.now()
	h.mu.Lock()
	defer h.mu.Unlock()
	a := h.agents[name]
	return a != nil && a.BlockedUntil.After(now)
}

// Kick ends an agent's streams; it comes back on its own, if it may.
func (h *Hub) Kick(name string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.kick(name)
}

func (h *Hub) kick(name string) {
	for s := range h.streams[name] {
		close(s.revoked)
	}
	delete(h.streams, name)
}

func peerAddress(ctx context.Context) string {
	p, ok := peer.FromContext(ctx)
	if !ok {
		return ""
	}
	host, _, err := net.SplitHostPort(p.Addr.String())
	if err != nil {
		return p.Addr.String()
	}
	if a, err := netip.ParseAddr(host); err == nil {
		return a.Unmap().String()
	}
	return host
}

// admit refuses a key that is put aside or comes from the wrong address.
func (h *Hub) admit(ctx context.Context, name string) error {
	if h.blocked(name) {
		return errFlood
	}
	from, bound := peerAddress(ctx), ""
	if h.Address != nil {
		var err error
		if bound, err = h.Address(ctx, name); err != nil {
			log.Printf("agent address lookup: %v", err)
			return status.Error(codes.Unavailable, "cannot check the agent key")
		}
	}
	now := h.now()
	h.mu.Lock()
	defer h.mu.Unlock()
	// One removed meanwhile is not brought back.
	a := h.agents[name]
	if bound != "" && bound != from {
		if a != nil {
			a.Refused, a.RefusedAt = from, now
		}
		return errAddress
	}
	if a != nil {
		a.IP, a.Refused, a.RefusedAt = from, "", time.Time{}
	}
	return nil
}
