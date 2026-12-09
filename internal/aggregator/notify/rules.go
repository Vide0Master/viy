package notify

import (
	"cmp"
	"slices"
	"time"

	"github.com/Vide0Master/viy/internal/aggregator/db"
	"github.com/Vide0Master/viy/internal/aggregator/monitor"
	"github.com/Vide0Master/viy/internal/status"
)

var icons = map[status.Effect]string{status.OK: "🟩", status.Degraded: "⚠️", status.Outage: "‼️"}

var builtinNames = map[string]map[string]string{
	"en": {"down": "Down", "slow": "Slow", "expiring": "Certificate expires soon", "up": "Operational", "nodata": "No data"},
	"uk": {"down": "Не працює", "slow": "Повільно", "expiring": "Сертифікат скоро закінчується", "up": "Працює", "nodata": "Немає даних"},
	"ru": {"down": "Не работает", "slow": "Медленно", "expiring": "Сертификат скоро истекает", "up": "Работает", "nodata": "Нет данных"},
}

// internalMarks follow what visitors are not shown.
var internalMarks = map[string]string{"en": " (internal)", "uk": " (внутрішнє)", "ru": " (внутреннее)"}

var recoveredMarks = map[string]string{
	"en": " → ✅ recovered after %d min",
	"uk": " → ✅ відновлено через %d хв",
	"ru": " → ✅ восстановлено через %d мин",
}

// definition finds a status by ID; 0, or one that is gone, is "no data".
func definition(defs []status.Status, id int64) status.Status {
	i := slices.IndexFunc(defs, func(d status.Status) bool { return d.ID == id })
	if i < 0 {
		i = slices.IndexFunc(defs, func(d status.Status) bool { return d.Builtin == "nodata" })
	}
	if i < 0 {
		return status.Status{Builtin: "nodata"}
	}
	return defs[i]
}

// text carries no address and no error; it says when visitors do not see this.
func text(s monitor.Snapshot, service monitor.ServiceState, language string) string {
	d := definition(s.Defs, service.Full)
	name := d.Translations[language]
	if name == "" {
		name = d.Name
	}
	if name == "" {
		name = builtinNames[language][d.Builtin]
	}
	icon := icons[d.Effect]
	if icon == "" {
		icon = "❓"
	}
	line := icon + " " + serviceTitle(s, service.Service, language) + " — " + name
	if service.Full != service.Status {
		line += internalMarks[language]
	}
	return line
}

// serviceTitle is the name with its group in front.
func serviceTitle(s monitor.Snapshot, service db.Service, language string) string {
	title := cmp.Or(service.Translations[language], service.Name)
	for _, g := range s.Groups {
		if g.ID == service.Group {
			title = g.Name + " / " + title
		}
	}
	return title
}

// silent services are not told about: nothing watches them, or announced work
// or an incident holds their status, and the admin says what happens there.
func silent(s monitor.ServiceState) bool {
	return len(s.Checks) == 0 && s.Source != "manual" || s.Maintenance || s.Source == "incident"
}

// seed is what a newly bound chat is taken to know.
func seed(s monitor.Snapshot) map[int64]int64 {
	out := map[int64]int64{}
	for _, service := range s.Services {
		if silent(service) || service.Full == 0 {
			continue
		}
		if definition(s.Defs, service.Full).Effect == status.OK && !service.Settled {
			continue
		}
		out[service.ID] = service.Full
	}
	return out
}

// next compares the page with what the chat knows. quiet is to be remembered
// without a word; due are the changes to tell now. noData keeps since when
// each service has had none.
func next(s monitor.Snapshot, sent map[int64]int64, noData map[int64]time.Time, now time.Time) (quiet map[int64]int64, due []monitor.ServiceState) {
	quiet = map[int64]int64{}
	for _, service := range s.Services {
		if silent(service) {
			delete(noData, service.ID)
			continue
		}
		last, known := sent[service.ID]
		if service.Full != 0 || !known || last == 0 {
			delete(noData, service.ID)
		}
		if known && last == service.Full {
			continue
		}
		report := false
		switch effect := definition(s.Defs, service.Full).Effect; {
		case effect == status.Degraded || effect == status.Outage:
			report = true
		case effect == status.OK:
			if !service.Settled {
				continue
			}
			if !known {
				quiet[service.ID] = service.Full
				continue
			}
			report = true
		case known: // no data, after something else
			since, counting := noData[service.ID]
			if !counting {
				since, noData[service.ID] = now, now
			}
			report = now.Sub(since) > service.FullGrace
		}
		if report {
			due = append(due, service)
		}
	}
	return quiet, due
}
