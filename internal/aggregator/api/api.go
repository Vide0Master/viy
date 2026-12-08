// Package api serves the pages and their JSON API.
package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"net/netip"
	"path"
	"strings"
	"time"

	"github.com/Vide0Master/viy/internal/aggregator/auth"
	"github.com/Vide0Master/viy/internal/aggregator/db"
	"github.com/Vide0Master/viy/internal/aggregator/history"
	"github.com/Vide0Master/viy/internal/aggregator/hub"
	"github.com/Vide0Master/viy/internal/aggregator/issues"
	"github.com/Vide0Master/viy/internal/aggregator/mailer"
	"github.com/Vide0Master/viy/internal/aggregator/metrics"
	"github.com/Vide0Master/viy/internal/aggregator/monitor"
	"github.com/Vide0Master/viy/internal/aggregator/notify"
	"github.com/Vide0Master/viy/internal/aggregator/subscribe"
)

type Options struct {
	DB    *db.DB
	Auth  *auth.Auth
	Hub   *hub.Hub
	Store *metrics.Store
	// Monitor holds what the pages show; Reload fills it.
	Monitor *monitor.Monitor
	// Backups is where a copy of the database goes before a restore; "" makes none.
	Backups string
	// History keeps what was measured.
	History *history.Recorder
	// Changelog is the history of this build.
	Changelog string
	// Notify tells Telegram about status changes.
	Notify *notify.Notifier
	// Subscribe writes to those following an event; nil makes one that is not run.
	Subscribe *subscribe.Service
	// Server and Fingerprint go into the config shown for a new agent.
	Server, Fingerprint string
	Static              fs.FS // the built panel; nil serves nothing
	// Issues is what is wrong now; nil knows of nothing.
	Issues *issues.Board
	// SendMail and DetectMail are the outside world; nil is the real one.
	SendMail   func(ctx context.Context, m db.Mail, to, subject, body string) error
	DetectMail func(ctx context.Context, email string) (mailer.Found, bool, error)
	// TrustedProxies may say who the client is and that it came over HTTPS.
	TrustedProxies []netip.Prefix
}

func New(o Options) http.Handler {
	mux := http.NewServeMux()
	changes := &changer{Options: o}
	o.Monitor.Release = func(service int64) {
		if err := changes.change(context.Background(), func(ctx context.Context) error { return o.DB.SetManual(ctx, service, 0, false) }); err != nil {
			log.Printf("manual status: %v", err)
		}
	}
	o.admin(mux, changes)
	changes.routes(mux)
	changes.incidentRoutes(mux)
	changes.backupRoutes(mux)
	o.notifications(mux)
	o.historyRoutes(mux)
	o.mailRoutes(mux)
	o.issueRoutes(mux)
	o.agentSettingsRoutes(mux)
	if o.Subscribe == nil {
		o.Subscribe = subscribe.New(subscribe.Options{DB: o.DB})
	}
	o.subscribeRoutes(mux)
	o.pushRoutes(mux)
	o.appearanceRoutes(mux, changes)
	mux.Handle("GET /api/changelog", o.protect(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"text": o.Changelog})
	}))
	mux.HandleFunc("GET /api/public", o.public)
	mux.Handle("GET /api/agents", o.protect(o.listAgents))
	mux.Handle("PUT /api/agents/{agent}/address", o.protect(o.bindAgent))
	mux.Handle("GET /api/agents/{agent}/metrics", o.protect(func(w http.ResponseWriter, r *http.Request) {
		points := o.Store.Series(r.PathValue("agent"), r.URL.Query().Get("name"), time.Now())
		if points == nil {
			points = []metrics.Point{}
		}
		writeJSON(w, http.StatusOK, points)
	}))
	mux.Handle("GET /api/stream", o.protect(o.stream))
	if o.Static != nil {
		mux.Handle("GET /", pageFiles(o.Static))
	}
	guarded := http.NewCrossOriginProtection().Handler(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The admin's browser, not the server, asks GitHub about newer commits.
		// Framing the panel would let another page trick the admin into clicking "revoke".
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' blob:; connect-src 'self' https://api.github.com; frame-ancestors 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		guarded.ServeHTTP(w, r)
	})
}

// pageFiles serves the built files; any other address gets the page itself, which decides what to show there.
func pageFiles(static fs.FS) http.Handler {
	files := http.FileServerFS(static)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.Trim(path.Clean(r.URL.Path), "/")
		first, _, _ := strings.Cut(name, "/")
		info, err := fs.Stat(static, name)
		switch {
		case name == "" || err == nil && !info.IsDir():
			files.ServeHTTP(w, r)
		case first == "api" || first == "assets":
			http.NotFound(w, r)
		default:
			http.ServeFileFS(w, r, static, "index.html")
		}
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v) // fails only when the client is gone
}

func (o Options) stream(w http.ResponseWriter, r *http.Request) {
	updates, cancel := o.Hub.Subscribe()
	defer cancel()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	// nginx buffers responses by default, which would hold events back for as long as the buffer takes to fill.
	w.Header().Set("X-Accel-Buffering", "no")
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
	state := func() bool {
		s := o.snapshot()
		return send("agents", o.Hub.Agents()) && send("state", map[string]any{"banner": s.Banner, "services": s.Services})
	}
	ok := state()
	for ok {
		select {
		case <-r.Context().Done():
			return
		case u := <-updates:
			ok = send("metric", u)
		case <-tick.C:
			ok = o.loggedIn(r) && state()
		}
	}
}
