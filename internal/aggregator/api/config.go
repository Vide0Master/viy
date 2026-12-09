package api

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"sync"

	"github.com/Vide0Master/viy/internal/aggregator/db"
	"github.com/Vide0Master/viy/internal/aggregator/monitor"
	"github.com/Vide0Master/viy/internal/status"
)

const maxConfigBody = 64 << 10

// Reload hands the stored configuration to the monitor.
func Reload(ctx context.Context, d *db.DB, m *monitor.Monitor) error {
	defs, err := d.Statuses(ctx)
	if err != nil {
		return err
	}
	groups, err := d.Groups(ctx)
	if err != nil {
		return err
	}
	services, err := d.Services(ctx)
	if err != nil {
		return err
	}
	windows, err := d.Maintenances(ctx)
	if err != nil {
		return err
	}
	incidents, err := d.Incidents(ctx)
	if err != nil {
		return err
	}
	m.SetMaintenance(windows)
	m.SetIncidents(incidents)
	m.Load(defs, groups, services)
	return nil
}

// changer applies configuration changes one at a time, so an older reading is
// never loaded after a newer one.
type changer struct {
	Options
	mu sync.Mutex
}

func (c *changer) change(ctx context.Context, write func(context.Context) error) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	// A client that hangs up must not leave the monitor behind the database.
	ctx = context.WithoutCancel(ctx)
	if err := write(ctx); err != nil {
		return err
	}
	if err := Reload(ctx, c.DB, c.Monitor); err != nil {
		return err
	}
	c.Hub.Refresh()
	return nil
}

func (c *changer) routes(mux *http.ServeMux) {
	mux.Handle("GET /api/config", c.protect(c.config))
	resource(c, mux, "statuses", func(id int64, v *status.Status) { v.ID = id }, c.DB.SaveStatus, c.DB.DeleteStatus)
	resource(c, mux, "groups", func(id int64, v *db.Group) { v.ID = id }, c.DB.SaveGroup, c.DB.DeleteGroup)
	resource(c, mux, "services", func(id int64, v *db.Service) { v.ID = id }, c.DB.SaveService, c.DB.DeleteService)
	mux.Handle("PUT /api/services/{id}/manual", c.protect(func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			writeError(w, db.ErrNotFound)
			return
		}
		var body struct {
			Status    int64
			UntilData bool
		}
		if !decode(w, r, maxConfigBody, &body) {
			return
		}
		// While the checks say all is well, "until data returns" would end at once.
		s := c.snapshot()
		for _, x := range s.Services {
			if x.ID == id && slices.ContainsFunc(s.Defs, func(d status.Status) bool { return d.ID == x.Auto && d.Effect == status.OK }) {
				body.UntilData = false
			}
		}
		c.finish(w, c.change(r.Context(), func(ctx context.Context) error {
			return c.DB.SetManual(ctx, id, body.Status, body.UntilData)
		}))
	}))
	mux.Handle("POST /api/services/{id}/move", c.protect(func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			writeError(w, db.ErrNotFound)
			return
		}
		var body struct {
			Group int64
			IDs   []int64
		}
		if !decode(w, r, maxConfigBody, &body) {
			return
		}
		c.finish(w, c.change(r.Context(), func(ctx context.Context) error {
			return c.DB.MoveService(ctx, id, body.Group, body.IDs)
		}))
	}))
	mux.Handle("POST /api/order/{kind}", c.protect(func(w http.ResponseWriter, r *http.Request) {
		var body struct{ IDs []int64 }
		if !decode(w, r, maxConfigBody, &body) {
			return
		}
		c.finish(w, c.change(r.Context(), func(ctx context.Context) error {
			return c.DB.Reorder(ctx, r.PathValue("kind"), body.IDs)
		}))
	}))
}

// finish answers a change that returns nothing.
func (c *changer) finish(w http.ResponseWriter, err error) {
	if err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// resource adds create, replace and delete routes for one kind of object.
func resource[T any](c *changer, mux *http.ServeMux, kind string, setID func(int64, *T),
	save func(context.Context, *T) error, remove func(context.Context, int64) error) {
	store := func(w http.ResponseWriter, r *http.Request, id int64, ok int) {
		v := new(T)
		if !decode(w, r, maxConfigBody, v) {
			return
		}
		setID(id, v)
		if err := c.change(r.Context(), func(ctx context.Context) error { return save(ctx, v) }); err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, ok, v)
	}
	withID := func(next func(http.ResponseWriter, *http.Request, int64)) http.Handler {
		return c.protect(func(w http.ResponseWriter, r *http.Request) {
			id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
			if err != nil || id <= 0 {
				writeError(w, db.ErrNotFound)
				return
			}
			next(w, r, id)
		})
	}
	mux.Handle("POST /api/"+kind, c.protect(func(w http.ResponseWriter, r *http.Request) {
		store(w, r, 0, http.StatusCreated)
	}))
	mux.Handle("PUT /api/"+kind+"/{id}", withID(func(w http.ResponseWriter, r *http.Request, id int64) {
		store(w, r, id, http.StatusOK)
	}))
	mux.Handle("DELETE /api/"+kind+"/{id}", withID(func(w http.ResponseWriter, r *http.Request, id int64) {
		c.finish(w, c.change(r.Context(), func(ctx context.Context) error { return remove(ctx, id) }))
	}))
}

func decode(w http.ResponseWriter, r *http.Request, limit int64, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit)).Decode(v); err != nil {
		writeCode(w, http.StatusBadRequest, "bad_request")
		return false
	}
	return true
}

func (c *changer) config(w http.ResponseWriter, r *http.Request) {
	defs, err := c.DB.Statuses(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	groups, err := c.DB.Groups(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	services, err := c.DB.Services(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	tags, err := c.DB.Tags(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"statuses": defs, "groups": groups, "services": services, "tags": tags})
}
