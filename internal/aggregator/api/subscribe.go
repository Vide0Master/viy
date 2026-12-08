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
	"github.com/Vide0Master/viy/internal/aggregator/subscribe"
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

// language falls back to English.
func language(l string) string {
	if l == "uk" || l == "ru" {
		return l
	}
	return "en"
}

func (o Options) pushRoutes(mux *http.ServeMux) {
	limit := &asks{client: map[string][]time.Time{}}
	view := func(w http.ResponseWriter, r *http.Request) {
		p, err := o.DB.Push(r.Context())
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"enabled": p.Enabled})
	}
	mux.Handle("GET /api/push", o.protect(view))
	mux.Handle("PUT /api/push", o.protect(func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Enabled bool }
		if !decode(w, r, maxBody, &body) {
			return
		}
		p, err := o.DB.Push(r.Context())
		if err == nil && body.Enabled && p.Private == "" {
			p, err = subscribe.NewPushKeys()
		}
		if err == nil {
			p.Enabled = body.Enabled
			err = o.DB.SavePush(r.Context(), p)
		}
		if err != nil {
			writeError(w, err)
			return
		}
		view(w, r)
	}))
	mux.HandleFunc("POST /api/push/subscribe", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Kind     string
			ID       int64
			Language string
			Device   subscribe.Device
		}
		if !decode(w, r, maxBody, &body) {
			return
		}
		if err := body.Device.Check(); err != nil {
			writeError(w, err)
			return
		}
		if !limit.allow(o.client(r), time.Now()) {
			writeError(w, auth.ErrThrottled)
			return
		}
		if err := o.Subscribe.AskPush(r.Context(), body.Kind, body.ID, language(body.Language), body.Device); err != nil {
			writeError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	// Knowing a browser's endpoint is knowing its secret: only it can ask these two.
	mux.HandleFunc("POST /api/push/following", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Endpoint string }
		if !decode(w, r, maxBody, &body) {
			return
		}
		following, err := o.DB.Following(r.Context(), body.Endpoint)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, following)
	})
	mux.HandleFunc("POST /api/push/unsubscribe", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Endpoint, Kind string
			ID             int64
		}
		if !decode(w, r, maxBody, &body) {
			return
		}
		if err := o.DB.UnsubscribePush(r.Context(), body.Endpoint, body.Kind, body.ID); err != nil {
			writeError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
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
		if !limit.allow(o.client(r), time.Now()) {
			writeError(w, auth.ErrThrottled)
			return
		}
		if err := o.Subscribe.Ask(r.Context(), body.Kind, body.ID, email, language(body.Language)); err != nil {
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
