package api

import (
	"context"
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
	// Push is the key browsers subscribe with; "" means they may not.
	Push string `json:"push,omitempty"`
	// Subscriptions says they may be followed by mail.
	Subscriptions bool `json:"subscriptions"`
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
	ID   int64  `json:"id"`   // 0 holds the services outside any group
	Name string `json:"name"` // "" for those
	// Open is how the group is first shown; Banner summarises it for the heading
	// while shut, in the words of the page's own banner.
	Open     bool            `json:"open"`
	Banner   string          `json:"banner"`
	Services []publicService `json:"services"`
}

type publicService struct {
	ID   int64  `json:"id"`
	View string `json:"view"`
	publicName
	Logo        string `json:"logo,omitempty"`
	LogoDark    string `json:"logoDark,omitempty"`
	Status      int64  `json:"status"`
	Maintenance bool   `json:"maintenance,omitempty"`
}

// publicName is a service's name with its translations.
type publicName struct {
	Name         string            `json:"name"`
	Translations map[string]string `json:"translations,omitempty"`
}

func nameOf(s db.Service) publicName { return publicName{s.Name, s.Translations} }

func publicView(s monitor.Snapshot) publicPage {
	var nodata int64
	maintained := int64(db.UnderMaintenance)
	for _, d := range s.Defs {
		switch d.Builtin {
		case "nodata":
			nodata = d.ID
		case "maintenance":
			maintained = d.ID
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
		if state.Maintenance {
			used[maintained] = true
		}
		services[state.Service.Group] = append(services[state.Service.Group], publicService{state.ID, state.Service.View, nameOf(state.Service), state.Service.Logo, state.Service.LogoDark, id, state.Maintenance})
	}
	page := publicPage{Banner: s.Banner, Statuses: []publicStatus{}, Groups: []publicGroup{}}
	for _, d := range s.Defs {
		if used[d.ID] {
			page.Statuses = append(page.Statuses, statusView(d))
		}
	}
	// The definitions stand in priority order: the earlier a status, the worse.
	rank := map[int64]int{}
	for i, d := range s.Defs {
		rank[d.ID] = i
	}
	add := func(g db.Group) {
		list := services[g.ID]
		if len(list) == 0 {
			return
		}
		worst := int64(db.UnderMaintenance)
		for _, x := range list {
			if !x.Maintenance && (worst == db.UnderMaintenance || rank[x.Status] < rank[worst]) {
				worst = x.Status
			}
		}
		open := g.Display != "collapsed"
		if g.Display == "worse" {
			// A threshold that was deleted meanwhile leaves the group open.
			limit, known := rank[g.WorseThan]
			open = !known || worst != db.UnderMaintenance && worst != nodata && rank[worst] < limit
		}
		var working []int64
		for _, x := range list {
			if !x.Maintenance {
				working = append(working, x.Status)
			}
		}
		summary := "maintenance"
		if len(working) > 0 {
			summary = status.Banner(s.Defs, working)
		}
		page.Groups = append(page.Groups, publicGroup{g.ID, g.Name, open, summary, list})
	}
	add(db.Group{})
	for _, g := range s.Groups {
		add(g)
	}
	return page
}

func statusView(d status.Status) publicStatus {
	return publicStatus{d.ID, d.Builtin, d.Name, d.Translations, d.Icon, d.Color}
}

func (o Options) snapshot() monitor.Snapshot { return o.Monitor.Snapshot(o.Hub.Capable()) }

// followable says visitors may follow events by mail.
func (o Options) followable(ctx context.Context) (bool, error) {
	m, err := o.DB.Mail(ctx)
	return m.Server != "" && m.Subscriptions, err
}

// pushKey is empty while browser notifications are off.
func (o Options) pushKey(ctx context.Context) (string, error) {
	p, err := o.DB.Push(ctx)
	if !p.Enabled {
		return "", err
	}
	return p.Public, err
}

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
	if page.Subscriptions, err = o.followable(r.Context()); err != nil {
		writeError(w, err)
		return
	}
	if page.Push, err = o.pushKey(r.Context()); err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, page)
}
