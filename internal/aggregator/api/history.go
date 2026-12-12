package api

import (
	"cmp"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/Vide0Master/viy/internal/aggregator/checklog"
	"github.com/Vide0Master/viy/internal/aggregator/db"
	"github.com/Vide0Master/viy/internal/aggregator/history"
	"github.com/Vide0Master/viy/internal/aggregator/monitor"
	"github.com/Vide0Master/viy/internal/status"
)

type serviceHistory struct {
	Uptime *float64      `json:"uptime"` // percent; null with nothing known
	Days   []history.Day `json:"days"`
}

type publicDetail struct {
	publicName
	Logo     string          `json:"logo,omitempty"`
	LogoDark string          `json:"logoDark,omitempty"`
	View     string          `json:"view"`
	Status   int64           `json:"status"`
	Statuses []publicStatus  `json:"statuses"`
	Points   []history.Point `json:"points"`
	Events   []publicEvent   `json:"events"`
	// Maintenance is announced work going on right now.
	Maintenance bool `json:"maintenance,omitempty"`
	serviceHistory
	Incidents     []publicIncident    `json:"incidents"`
	Notices       []publicMaintenance `json:"notices"` // the maintenance
	Subscriptions bool                `json:"subscriptions"`
	Push          string              `json:"push,omitempty"`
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

const (
	maxEvents     = 100 // on the page of one service
	maxPastEvents = 500
)

type pastEvent struct {
	At      int64 `json:"at"` // unix milliseconds
	Service int64 `json:"service"`
	publicName
	Status int64 `json:"status"`
}

// hasPage tells whether visitors get the days and a page of the service; "status" gives them the badge alone.
func hasPage(view string) bool { return view == "history" || view == "days" }

// publicEvents lists what happened on the days the page draws, newest first.
func (o Options) publicEvents(w http.ResponseWriter, r *http.Request) {
	settings, events, now, err := o.days(r)
	if err != nil {
		writeError(w, err)
		return
	}
	since := now.UTC().Truncate(24*time.Hour).AddDate(0, 0, 1-settings.PageDays).Unix()
	s := o.snapshot()
	past := []pastEvent{}
	for _, service := range s.Services {
		if !hasPage(service.Service.View) {
			continue
		}
		for _, e := range events[service.ID] {
			if e.At >= since {
				past = append(past, pastEvent{e.At * 1000, service.ID, nameOf(service.Service), e.Status})
			}
		}
	}
	slices.SortStableFunc(past, func(a, b pastEvent) int { return cmp.Compare(b.At, a.At) })
	past = past[:min(len(past), maxPastEvents)]
	used := map[int64]bool{}
	for _, e := range past {
		used[e.Status] = true
	}
	incidents, err := o.incidents(r.Context(), s, func(i db.Incident) bool { return resolved(i) && i.Updates[0].At >= since })
	if err != nil {
		writeError(w, err)
		return
	}
	// The one resolved last comes first.
	slices.SortStableFunc(incidents, func(a, b publicIncident) int { return cmp.Compare(b.Updates[0].At, a.Updates[0].At) })
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"statuses": usedStatuses(s, used), "events": past, "incidents": incidents})
}

// inDays marks the statuses the days name.
func inDays(used map[int64]bool, h serviceHistory) {
	for _, d := range h.Days {
		for _, p := range d.Parts {
			used[p.Status] = true
		}
	}
}

// usedStatuses describes the statuses named in events; 0 stands for "no data".
func usedStatuses(s monitor.Snapshot, used map[int64]bool) []publicStatus {
	out := []publicStatus{}
	for _, d := range s.Defs {
		if used[d.ID] || d.Builtin == "nodata" && used[0] {
			out = append(out, statusView(d))
		}
	}
	return out
}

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
	snapshot := o.snapshot()
	used := map[int64]bool{}
	for _, s := range snapshot.Services {
		if hasPage(s.Service.View) {
			b := bars(events[s.ID], settings.PageDays, now)
			inDays(used, b)
			services[strconv.FormatInt(s.ID, 10)] = b
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"pageDays": settings.PageDays, "services": services, "statuses": usedStatuses(snapshot, used)})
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
	if service == nil || !hasPage(service.Service.View) {
		writeError(w, db.ErrNotFound)
		return
	}
	var all [][]history.Point
	for _, c := range service.Service.Checks {
		// Visitors of a service shown by days get no response graph.
		if c.Internal || service.Service.View != "history" {
			continue
		}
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
	out := publicDetail{publicName: nameOf(service.Service), Logo: service.Service.Logo, LogoDark: service.Service.LogoDark, View: service.Service.View, Status: service.Status, Maintenance: service.Maintenance,
		Points: history.Combine(all), Events: []publicEvent{}, serviceHistory: bars(events[service.ID], settings.PageDays, now)}
	used := map[int64]bool{service.Status: true}
	list := events[service.ID]
	for i := len(list) - 1; i >= 0 && len(out.Events) < maxEvents; i-- {
		out.Events = append(out.Events, publicEvent{list[i].At * 1000, list[i].Status})
		used[list[i].Status] = true
	}
	if i := slices.IndexFunc(s.Defs, func(d status.Status) bool { return d.Builtin == "nodata" }); i >= 0 && out.Status == 0 {
		out.Status = s.Defs[i].ID
		used[out.Status] = true
	}
	inDays(used, out.serviceHistory)
	out.Statuses = usedStatuses(s, used)
	// What is wrong or announced for this service, as the main page tells it.
	if out.Incidents, err = o.incidents(r.Context(), s, func(i db.Incident) bool {
		return !resolved(i) && slices.ContainsFunc(i.Services, func(a db.Affected) bool { return a.ID == service.ID })
	}); err != nil {
		writeError(w, err)
		return
	}
	announced, err := o.announced(r.Context(), s, now)
	if err != nil {
		writeError(w, err)
		return
	}
	out.Notices = slices.DeleteFunc(announced, func(m publicMaintenance) bool {
		return !slices.ContainsFunc(m.Services, func(a publicAffected) bool { return a.ID == service.ID })
	})
	if out.Subscriptions, err = o.followable(r.Context()); err != nil {
		writeError(w, err)
		return
	}
	if out.Push, err = o.pushKey(r.Context()); err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, out)
}

// checkLog gives the runs of a check as an administrator reads them: what is stored of the
// warnings and errors before the runs the memory still holds, then those, oldest first.
func (o Options) checkLog(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeCode(w, http.StatusBadRequest, "bad_request")
		return
	}
	stored, err := o.DB.CheckLog(r.Context(), id, 0)
	if err != nil {
		writeError(w, err)
		return
	}
	recent := o.Monitor.Log(id)
	out := []checklog.Entry{}
	for _, e := range stored {
		if len(recent) == 0 || e.At < recent[0].At {
			out = append(out, e)
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, append(out, recent...))
}

func (o Options) historyRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/public/history", o.publicHistory)
	mux.HandleFunc("GET /api/public/services/{id}", o.publicService)
	mux.HandleFunc("GET /api/public/events", o.publicEvents)
	mux.Handle("GET /api/services/{id}/history", o.protect(func(w http.ResponseWriter, r *http.Request) {
		snapshot, service := o.find(r)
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
		behind := bars(events[service.ID], settings.PageDays, now)
		used := map[int64]bool{}
		inDays(used, behind)
		writeJSON(w, http.StatusOK, struct {
			publicName
			Checks []checkHistory `json:"checks"`
			serviceHistory
			Statuses []publicStatus `json:"statuses"`
		}{nameOf(service.Service), checks, behind, usedStatuses(snapshot, used)})
	}))
	mux.Handle("GET /api/checks/{id}/log", o.protect(o.checkLog))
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
