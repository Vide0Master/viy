package api

import (
	"net/http"
	"time"

	"github.com/Vide0Master/viy/internal/aggregator/db"
	"github.com/Vide0Master/viy/internal/aggregator/monitor"
	"github.com/Vide0Master/viy/internal/status"
)

// What a visitor sees. These types are separate from the stored ones on purpose:
// a field added there must not appear here by itself.
type publicPage struct {
	Banner   string         `json:"banner"`
	Statuses []publicStatus `json:"statuses"`
	Groups   []publicGroup  `json:"groups"`
	// Incidents are the unresolved ones; Maintenance is going on or to come.
	Incidents   []publicIncident    `json:"incidents"`
	Maintenance []publicMaintenance `json:"maintenance"`
}

type publicStatus struct {
	ID           int64             `json:"id"`
	Builtin      string            `json:"builtin,omitempty"`
	Name         string            `json:"name"`
	Translations map[string]string `json:"translations,omitempty"`
	Icon         string            `json:"icon"`
	Color        string            `json:"color"`
}

type publicGroup struct {
	Name     string          `json:"name"` // "" holds the services outside any group
	Services []publicService `json:"services"`
}

type publicService struct {
	ID          int64  `json:"id"`
	View        string `json:"view"`
	Name        string `json:"name"`
	Status      int64  `json:"status"`
	Maintenance bool   `json:"maintenance,omitempty"`
}

func publicView(s monitor.Snapshot) publicPage {
	var nodata int64
	for _, d := range s.Defs {
		if d.Builtin == "nodata" {
			nodata = d.ID
		}
	}
	used := map[int64]bool{nodata: true}
	services := map[int64][]publicService{} // by group; 0 is none
	for _, state := range s.Services {
		id := state.Status
		if id == 0 {
			id = nodata
		}
		used[id] = true
		services[state.Service.Group] = append(services[state.Service.Group], publicService{state.ID, state.Service.View, state.Service.Name, id, state.Maintenance})
	}
	page := publicPage{Banner: s.Banner, Statuses: []publicStatus{}, Groups: []publicGroup{}}
	for _, d := range s.Defs {
		if used[d.ID] {
			page.Statuses = append(page.Statuses, statusView(d))
		}
	}
	add := func(id int64, name string) {
		if list := services[id]; len(list) > 0 {
			page.Groups = append(page.Groups, publicGroup{name, list})
		}
	}
	add(0, "")
	for _, g := range s.Groups {
		add(g.ID, g.Name)
	}
	return page
}

func statusView(d status.Status) publicStatus {
	return publicStatus{d.ID, d.Builtin, d.Name, d.Translations, d.Icon, d.Color}
}

func (o Options) snapshot() monitor.Snapshot { return o.Monitor.Snapshot(o.Hub.Capable()) }

func (o Options) public(w http.ResponseWriter, r *http.Request) {
	s := o.snapshot()
	page := publicView(s)
	var err error
	if page.Incidents, err = o.incidents(r.Context(), s, func(i db.Incident) bool { return !resolved(i) }); err != nil {
		writeError(w, err)
		return
	}
	if page.Maintenance, err = o.announced(r.Context(), s, time.Now()); err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, page)
}
