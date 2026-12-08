package api

import (
	"net/http"
	"net/mail"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/Vide0Master/viy/internal/aggregator/auth"
	"github.com/Vide0Master/viy/internal/aggregator/db"
)

// Anybody may make the server write a letter, so how often is bounded: by one
// client, and by everybody together.
const (
	clientAsks, clientWindow = 5, 10 * time.Minute
	allAsks, allWindow       = 60, time.Hour
)

type asks struct {
	mu     sync.Mutex
	client map[string][]time.Time
	all    []time.Time
}

func (a *asks) allow(client string, now time.Time) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	older := func(window time.Duration) func(time.Time) bool {
		return func(at time.Time) bool { return now.Sub(at) >= window }
	}
	a.all = slices.DeleteFunc(a.all, older(allWindow))
	// Forgetting clients who stopped asking keeps the map from growing.
	for who, times := range a.client {
		if a.client[who] = slices.DeleteFunc(times, older(clientWindow)); len(a.client[who]) == 0 {
			delete(a.client, who)
		}
	}
	if len(a.all) >= allAsks || len(a.client[client]) >= clientAsks {
		return false
	}
	a.all = append(a.all, now)
	a.client[client] = append(a.client[client], now)
	return true
}

func (o Options) subscribeRoutes(mux *http.ServeMux) {
	limit := &asks{client: map[string][]time.Time{}}
	mux.HandleFunc("POST /api/subscribe", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Kind            string
			ID              int64
			Email, Language string
		}
		if !decode(w, r, maxBody, &body) {
			return
		}
		email := strings.ToLower(strings.TrimSpace(body.Email))
		if a, err := mail.ParseAddress(email); err != nil || a.Address != email || len(email) > 254 || strings.ContainsFunc(email, unicode.IsControl) {
			writeError(w, db.Invalid{Field: "email"})
			return
		}
		if body.Language != "uk" && body.Language != "ru" {
			body.Language = "en"
		}
		if !limit.allow(o.client(r), time.Now()) {
			writeError(w, auth.ErrThrottled)
			return
		}
		if err := o.Subscribe.Ask(r.Context(), body.Kind, body.ID, email, body.Language); err != nil {
			writeError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	// A button on the page posts here; opening the link of a letter changes nothing.
	for action, do := range map[string]func(*http.Request, string) (db.Subscriber, error){
		"confirm": func(r *http.Request, token string) (db.Subscriber, error) { return o.DB.Confirm(r.Context(), token) },
		"unsubscribe": func(r *http.Request, token string) (db.Subscriber, error) {
			return o.DB.Unsubscribe(r.Context(), token)
		},
	} {
		mux.HandleFunc("POST /api/subscription/"+action, func(w http.ResponseWriter, r *http.Request) {
			var body struct{ Token string }
			if !decode(w, r, maxBody, &body) {
				return
			}
			s, err := do(r, body.Token)
			if err != nil {
				writeError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, map[string]string{"kind": s.Kind, "title": s.Told.Title})
		})
	}
}
