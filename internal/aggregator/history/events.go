package history

import (
	"context"
	"log"
	"slices"
	"time"

	"github.com/Vide0Master/viy/internal/aggregator/db"
	"github.com/Vide0Master/viy/internal/aggregator/monitor"
	"github.com/Vide0Master/viy/internal/status"
)

// gap is the longest silence of the aggregator itself that still counts as a restart.
const gap = 2 * time.Minute

// Tracker writes down every change of a service's status.
type Tracker struct {
	db     *db.DB
	now    func() time.Time
	last   map[int64]db.Event
	noData map[int64]time.Time
}

// NewTracker reads where things stood. After a long stop it records that nothing
// is known since the aggregator was last alive.
func NewTracker(ctx context.Context, d *db.DB, now func() time.Time) (*Tracker, error) {
	last, err := d.LastEvents(ctx)
	if err != nil {
		return nil, err
	}
	alive, err := d.Alive(ctx)
	if err != nil {
		return nil, err
	}
	t := &Tracker{db: d, now: now, last: last, noData: map[int64]time.Time{}}
	if alive != 0 && now().Unix()-alive > int64(gap/time.Second) {
		for id, e := range last {
			if e.Status != 0 {
				if err := t.record(ctx, db.Event{Service: id, At: max(alive, e.At)}); err != nil {
					return nil, err
				}
			}
		}
	}
	return t, nil
}

func (t *Tracker) record(ctx context.Context, e db.Event) error {
	if err := t.db.AddEvent(ctx, e); err != nil {
		return err
	}
	t.last[e.Service] = e
	return nil
}

// Step compares what the page shows with what was written down last.
func (t *Tracker) Step(ctx context.Context, s monitor.Snapshot) error {
	now := t.now()
	for _, service := range s.Services {
		id := service.ID
		last, known := t.last[id]
		effect := ""
		if i := slices.IndexFunc(s.Defs, func(d status.Status) bool { return d.ID == service.Status }); i >= 0 {
			effect = string(s.Defs[i].Effect)
		}
		event := db.Event{Service: id, Status: service.Status, Effect: effect, At: now.Unix(), Cause: service.Cause, Detail: service.Detail}
		if service.Maintenance {
			// "maintenance" is no effect Days counts, so the window spares the uptime.
			event.Effect = "maintenance"
		}
		if service.Source != "" {
			delete(t.noData, id)
			// What is said about it matters as much as the status itself.
			if known && last.Status == event.Status && last.Effect == event.Effect && last.Cause == event.Cause && last.Detail == event.Detail {
				continue
			}
			if err := t.record(ctx, event); err != nil {
				return err
			}
			continue
		}
		if service.Status == 0 {
			if !known || last.Status == 0 {
				continue
			}
			since, waiting := t.noData[id]
			if !waiting {
				t.noData[id] = now
				continue
			}
			if now.Sub(since) < service.NoDataGrace {
				continue
			}
			if err := t.record(ctx, db.Event{Service: id, At: since.Unix()}); err != nil {
				return err
			}
			delete(t.noData, id)
			continue
		}
		delete(t.noData, id)
		held := last.Cause == "incident" || last.Cause == "maintenance" || last.Cause == "manual"
		if known && !held && last.Status == service.Status && last.Effect == effect {
			continue
		}
		if err := t.record(ctx, event); err != nil {
			return err
		}
	}
	return nil
}

// Run looks once a second until ctx ends.
func (t *Tracker) Run(ctx context.Context, snapshot func() monitor.Snapshot) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if err := t.Step(ctx, snapshot()); err != nil && ctx.Err() == nil {
				log.Printf("events: %v", err)
			}
		}
	}
}

// Day is how one UTC day went, in seconds. Time without data counts nowhere.
type Day struct {
	Date     string `json:"date"`
	Up       int64  `json:"up"`
	Degraded int64  `json:"degraded"`
	Down     int64  `json:"down"`
	Parts    []Part `json:"parts,omitempty"` // in order; none before the first event
}

// Part is a stretch of one day, in seconds from its start.
type Part struct {
	From   int64  `json:"from"`
	To     int64  `json:"to"`
	Status int64  `json:"status"` // 0 is no data
	Cause  string `json:"cause,omitempty"`
	Detail string `json:"detail,omitempty"`
}

// maxParts bounds what a flapping service sends and a bar can show.
const maxParts = 48

func addPart(parts []Part, p Part) []Part {
	if n := len(parts); n > 0 && parts[n-1].To == p.From && parts[n-1].Status == p.Status && parts[n-1].Cause == p.Cause && parts[n-1].Detail == p.Detail {
		parts[n-1].To = p.To
		return parts
	}
	parts = append(parts, p)
	if len(parts) <= maxParts {
		return parts
	}
	// shortcut: the shortest stretch is swallowed by its neighbour; its seconds stay in the totals.
	short := 1
	for i := 2; i < len(parts)-1; i++ {
		if parts[i].To-parts[i].From < parts[short].To-parts[short].From {
			short = i
		}
	}
	parts[short-1].To = parts[short].To
	return slices.Delete(parts, short, short+1)
}

// Days splits the events of one service, oldest first, into the last days
// ending today, and gives the share of known time it was not down.
func Days(events []db.Event, days int, now time.Time) ([]Day, *float64) {
	today := now.UTC().Truncate(24 * time.Hour)
	first := today.AddDate(0, 0, 1-days)
	out := make([]Day, days)
	for i := range out {
		out[i].Date = first.AddDate(0, 0, i).Format(time.DateOnly)
	}
	var up, down int64
	for i, e := range events {
		from, to := max(e.At, first.Unix()), now.Unix()
		if i+1 < len(events) {
			to = min(to, events[i+1].At)
		}
		for from < to {
			day := (from - first.Unix()) / 86400
			start := first.Unix() + day*86400
			end := min(to, start+86400)
			out[day].Parts = addPart(out[day].Parts, Part{from - start, end - start, e.Status, e.Cause, e.Detail})
			switch e.Effect {
			case "ok":
				out[day].Up += end - from
				up += end - from
			case "degraded":
				out[day].Degraded += end - from
				up += end - from
			case "outage":
				out[day].Down += end - from
				down += end - from
			}
			from = end
		}
	}
	if up+down == 0 {
		return out, nil
	}
	share := 100 * float64(up) / float64(up+down)
	return out, &share
}
