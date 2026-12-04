// Package api serves agent state and metrics over HTTP.
package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"viy/internal/aggregator/hub"
	"viy/internal/aggregator/metrics"
)

// shortcut: no authentication, the listener must stay on loopback until login exists (plan 5).
func New(h *hub.Hub, s *metrics.Store) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/agents", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, h.Agents())
	})
	mux.HandleFunc("GET /api/agents/{agent}/metrics", func(w http.ResponseWriter, r *http.Request) {
		points := s.Series(r.PathValue("agent"), r.URL.Query().Get("name"), time.Now())
		if points == nil {
			points = []metrics.Point{}
		}
		writeJSON(w, points)
	})
	mux.HandleFunc("GET /api/stream", func(w http.ResponseWriter, r *http.Request) {
		stream(w, r, h)
	})
	return mux
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v) // fails only when the client is gone
}

func stream(w http.ResponseWriter, r *http.Request, h *hub.Hub) {
	updates, cancel := h.Subscribe()
	defer cancel()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	flush := http.NewResponseController(w).Flush
	send := func(event string, v any) bool {
		data, err := json.Marshal(v)
		if err != nil {
			return false
		}
		if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, data); err != nil {
			return false
		}
		return flush() == nil
	}
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	ok := send("agents", h.Agents())
	for ok {
		select {
		case <-r.Context().Done():
			return
		case u := <-updates:
			ok = send("metric", u)
		case <-tick.C:
			ok = send("agents", h.Agents())
		}
	}
}
