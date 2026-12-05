package api

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/Vide0Master/viy/internal/aggregator/db"
	"github.com/Vide0Master/viy/internal/aggregator/history"
	"github.com/Vide0Master/viy/internal/aggregator/monitor"
)

type serviceHistory struct {
	Uptime *float64      `json:"uptime"` // percent; null with nothing known
	Days   []history.Day `json:"days"`
}

type publicDetail struct {
	Name     string          `json:"name"`
	Status   int64           `json:"status"`
	Statuses []publicStatus  `json:"statuses"`
	Points   []history.Point `json:"points"`
	Events   []publicEvent   `json:"events"`
	serviceHistory
}

type publicEvent struct {
	At     int64 `json:"at"` // unix milliseconds
	Status int64 `json:"status"`
}

type checkHistory struct {
	ID     int64           `json:"id"`
	Type   string          `json:"type"`
	Target string          `json:"target"`
	Agent  string          `json:"agent"`
	Points []history.Point `json:"points"`
}

const maxEvents = 100

// days reads the events behind the day bars of every service.
func (o Options) days(r *http.Request) (db.History, map[int64][]db.Event, time.Time, error) {
	settings, err := o.DB.History(r.Context())
	if err != nil {
		return settings, nil, time.Time{}, err
	}
	now := time.Now()
	since := now.UTC().Truncate(24*time.Hour).AddDate(0, 0, 1-settings.PageDays)
	events, err := o.DB.Events(r.Context(), since.Unix())
	return settings, events, now, err
}

func bars(events []db.Event, days int, now time.Time) serviceHistory {
	list, uptime := history.Days(events, days, now)
	return serviceHistory{uptime, list}
}

func (o Options) publicHistory(w http.ResponseWriter, r *http.Request) {
	settings, events, now, err := o.days(r)
	if err != nil {
		writeError(w, err)
		return
	}
	services := map[string]serviceHistory{}
	for _, s := range o.snapshot().Services {
		if s.Service.View == "history" {
			services[strconv.FormatInt(s.ID, 10)] = bars(events[s.ID], settings.PageDays, now)
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"pageDays": settings.PageDays, "services": services})
}

// find returns the service the address names.
func (o Options) find(r *http.Request) (monitor.Snapshot, *monitor.ServiceState) {
	s := o.snapshot()
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	i := slices.IndexFunc(s.Services, func(x monitor.ServiceState) bool { return x.ID == id })
	if err != nil || i < 0 {
		return s, nil
	}
	return s, &s.Services[i]
}

func (o Options) points(r *http.Request, series string) ([]history.Point, error) {
	return o.History.Range(r.Context(), series, r.URL.Query().Get("range"))
}

func writeHistoryError(w http.ResponseWriter, err error) {
	if errors.Is(err, history.ErrSpan) {
		writeCode(w, http.StatusBadRequest, "bad_request")
		return
	}
	writeError(w, err)
}

func (o Options) publicService(w http.ResponseWriter, r *http.Request) {
	s, service := o.find(r)
	// A service shown by status alone looks to visitors like one that is not there.
	if service == nil || service.Service.View != "history" {
		writeError(w, db.ErrNotFound)
		return
	}
	var all [][]history.Point
	for _, c := range service.Service.Checks {
		points, err := o.points(r, db.CheckSeries(c.ID))
		if err != nil {
			writeHistoryError(w, err)
			return
		}
		all = append(all, points)
	}
	settings, events, now, err := o.days(r)
	if err != nil {
		writeError(w, err)
		return
	}
	out := publicDetail{Name: service.Service.Name, Status: service.Status, Statuses: []publicStatus{},
		Points: history.Combine(all), Events: []publicEvent{}, serviceHistory: bars(events[service.ID], settings.PageDays, now)}
	used := map[int64]bool{service.Status: true}
	list := events[service.ID]
	for i := len(list) - 1; i >= 0 && len(out.Events) < maxEvents; i-- {
		out.Events = append(out.Events, publicEvent{list[i].At * 1000, list[i].Status})
		used[list[i].Status] = true
	}
	for _, d := range s.Defs {
		if d.Builtin == "nodata" {
			if used[0] {
				out.Statuses = append(out.Statuses, statusView(d))
			}
			if out.Status == 0 {
				out.Status = d.ID
			}
		} else if used[d.ID] {
			out.Statuses = append(out.Statuses, statusView(d))
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, out)
}

func (o Options) historyRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/public/history", o.publicHistory)
	mux.HandleFunc("GET /api/public/services/{id}", o.publicService)
	mux.Handle("GET /api/services/{id}/history", o.protect(func(w http.ResponseWriter, r *http.Request) {
		_, service := o.find(r)
		if service == nil {
			writeError(w, db.ErrNotFound)
			return
		}
		checks := []checkHistory{}
		for _, c := range service.Service.Checks {
			points, err := o.points(r, db.CheckSeries(c.ID))
			if err != nil {
				writeHistoryError(w, err)
				return
			}
			checks = append(checks, checkHistory{c.ID, c.Type, c.Target, c.Agent, points})
		}
		settings, events, now, err := o.days(r)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, struct {
			Name   string         `json:"name"`
			Checks []checkHistory `json:"checks"`
			serviceHistory
		}{service.Service.Name, checks, bars(events[service.ID], settings.PageDays, now)})
	}))
	mux.Handle("GET /api/agents/{agent}/history", o.protect(func(w http.ResponseWriter, r *http.Request) {
		points, err := o.points(r, db.AgentSeries(r.PathValue("agent"), r.URL.Query().Get("metric")))
		if err != nil {
			writeHistoryError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, points)
	}))
	mux.Handle("GET /api/history/settings", o.protect(func(w http.ResponseWriter, r *http.Request) {
		settings, err := o.DB.History(r.Context())
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, settings)
	}))
	mux.Handle("PUT /api/history/settings", o.protect(func(w http.ResponseWriter, r *http.Request) {
		var settings db.History
		if !decode(w, r, maxBody, &settings) {
			return
		}
		if err := o.DB.SaveHistory(r.Context(), settings); err != nil {
			writeError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
}
