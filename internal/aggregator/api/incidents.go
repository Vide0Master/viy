package api

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/Vide0Master/viy/internal/aggregator/db"
	"github.com/Vide0Master/viy/internal/aggregator/monitor"
)

type publicIncident struct {
	ID       int64            `json:"id"`
	Title    string           `json:"title"`
	Services []publicAffected `json:"services"`
	Updates  []publicUpdate   `json:"updates"` // newest first
}

type publicUpdate struct {
	At    int64  `json:"at"` // unix milliseconds
	Stage string `json:"stage"`
	Text  string `json:"text"`
}

type publicMaintenance struct {
	ID          int64  `json:"id"`
	Title       string `json:"title,omitempty"`
	Description string `json:"description"`
	Start       int64  `json:"start"` // unix milliseconds
	// End is the deadline now awaited, 0 for none; Message is what goes with it,
	// and Extended says an earlier one was missed.
	End      int64            `json:"end"`
	Message  string           `json:"message,omitempty"`
	Extended bool             `json:"extended,omitempty"`
	Services []publicAffected `json:"services"`
}

// publicAffected is what the page draws a service's small card from.
type publicAffected struct {
	ID int64 `json:"id"`
	publicName
	Logo     string `json:"logo,omitempty"`
	LogoDark string `json:"logoDark,omitempty"`
	Page     bool   `json:"page,omitempty"` // the service has a page of its own to go to
}

func affectedServices(s monitor.Snapshot, affected []db.Affected) []publicAffected {
	out := []publicAffected{}
	for _, service := range s.Services {
		if slices.ContainsFunc(affected, func(a db.Affected) bool { return a.ID == service.ID }) {
			v := service.Service
			out = append(out, publicAffected{service.ID, nameOf(v), v.Logo, v.LogoDark, v.View == "history"})
		}
	}
	return out
}

// incidents returns those the page wants, in what visitors may read.
func (o Options) incidents(ctx context.Context, s monitor.Snapshot, want func(db.Incident) bool) ([]publicIncident, error) {
	all, err := o.DB.Incidents(ctx)
	if err != nil {
		return nil, err
	}
	out := []publicIncident{}
	for _, i := range all {
		if len(i.Updates) == 0 || !want(i) {
			continue
		}
		p := publicIncident{ID: i.ID, Title: i.Title, Services: affectedServices(s, i.Services)}
		for _, u := range i.Updates {
			p.Updates = append(p.Updates, publicUpdate{u.At * 1000, u.Stage, u.Text})
		}
		out = append(out, p)
	}
	return out, nil
}

func resolved(i db.Incident) bool { return i.Resolved() }

// announced lists the maintenance that is going on or near enough to be told about.
func (o Options) announced(ctx context.Context, s monitor.Snapshot, now time.Time) ([]publicMaintenance, error) {
	all, err := o.DB.Maintenances(ctx)
	if err != nil {
		return nil, err
	}
	out := []publicMaintenance{}
	for _, m := range all {
		if m.End != 0 && m.End <= now.Unix() || m.Notice > 0 && now.Unix() < m.Start-m.Notice {
			continue
		}
		p := publicMaintenance{ID: m.ID, Title: m.Title, Description: m.Description, Start: m.Start * 1000, Services: affectedServices(s, m.Services)}
		if next, ok := m.Next(now.Unix()); ok {
			p.End, p.Message, p.Extended = next.At*1000, next.Message, next != m.Deadlines[0]
		}
		out = append(out, p)
	}
	return out, nil
}

func (c *changer) incidentRoutes(mux *http.ServeMux) {
	resource(c, mux, "maintenance", func(id int64, v *db.Maintenance) { v.ID = id }, c.DB.SaveMaintenance, c.DB.DeleteMaintenance)
	resource(c, mux, "tags", func(id int64, v *db.Tag) { v.ID = id }, c.DB.SaveTag, c.DB.DeleteTag)
	resource(c, mux, "templates", func(id int64, v *db.Template) { v.ID = id }, c.DB.SaveTemplate, c.DB.DeleteTemplate)
	mux.Handle("GET /api/incidents", c.protect(func(w http.ResponseWriter, r *http.Request) {
		incidents, err := c.DB.Incidents(r.Context())
		if err != nil {
			writeError(w, err)
			return
		}
		maintenance, err := c.DB.Maintenances(r.Context())
		if err != nil {
			writeError(w, err)
			return
		}
		followers, err := c.DB.Followers(r.Context())
		if err != nil {
			writeError(w, err)
			return
		}
		templates, err := c.DB.Templates(r.Context())
		if err != nil {
			writeError(w, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, map[string]any{"incidents": incidents, "maintenance": maintenance, "followers": followers, "templates": templates})
	}))
	mux.Handle("POST /api/incidents", c.protect(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			db.Incident
			Stage, Text string
		}
		if !decode(w, r, maxConfigBody, &body) {
			return
		}
		if err := c.change(r.Context(), func(ctx context.Context) error {
			return c.DB.CreateIncident(ctx, &body.Incident, db.Update{At: time.Now().Unix(), Stage: body.Stage, Text: body.Text})
		}); err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]int64{"id": body.ID})
	}))
	withID := func(next func(*http.Request, http.ResponseWriter, int64)) http.Handler {
		return c.protect(func(w http.ResponseWriter, r *http.Request) {
			id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
			if err != nil || id <= 0 {
				writeError(w, db.ErrNotFound)
				return
			}
			next(r, w, id)
		})
	}
	mux.Handle("PUT /api/incidents/{id}", withID(func(r *http.Request, w http.ResponseWriter, id int64) {
		var body db.Incident
		if decode(w, r, maxConfigBody, &body) {
			body.ID = id
			c.finish(w, c.change(r.Context(), func(ctx context.Context) error { return c.DB.SaveIncident(ctx, &body) }))
		}
	}))
	mux.Handle("POST /api/incidents/{id}/updates", withID(func(r *http.Request, w http.ResponseWriter, id int64) {
		var body db.Update
		if decode(w, r, maxConfigBody, &body) {
			body.At = time.Now().Unix()
			c.finish(w, c.change(r.Context(), func(ctx context.Context) error { return c.DB.AddUpdate(ctx, id, body) }))
		}
	}))
	mux.Handle("PUT /api/incidents/{id}/updates/{update}", withID(func(r *http.Request, w http.ResponseWriter, id int64) {
		update, err := strconv.ParseInt(r.PathValue("update"), 10, 64)
		if err != nil {
			writeError(w, db.ErrNotFound)
			return
		}
		var body db.Update
		if decode(w, r, maxConfigBody, &body) {
			c.finish(w, c.change(r.Context(), func(ctx context.Context) error { return c.DB.EditUpdate(ctx, id, update, body.Text) }))
		}
	}))
	mux.Handle("DELETE /api/incidents/{id}", withID(func(r *http.Request, w http.ResponseWriter, id int64) {
		c.finish(w, c.change(r.Context(), func(ctx context.Context) error { return c.DB.DeleteIncident(ctx, id) }))
	}))
	mux.Handle("POST /api/maintenance/{id}/finish", withID(func(r *http.Request, w http.ResponseWriter, id int64) {
		c.finish(w, c.change(r.Context(), func(ctx context.Context) error { return c.DB.FinishMaintenance(ctx, id, time.Now().Unix()) }))
	}))
}
