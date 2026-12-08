package subscribe

import (
	"testing"

	"github.com/Vide0Master/viy/internal/aggregator/db"
)

// A trouble someone told of can be announced before anyone has looked into it.
func TestAReportedIncidentHasItsWords(t *testing.T) {
	w := setup(t)
	i := db.Incident{Title: "Down"}
	must(t, w.d.CreateIncident(ctx, &i, db.Update{At: w.now.Unix(), Stage: "reported"}))
	for _, language := range []string{"en", "uk", "ru"} {
		if spoken(language).headings["reported"] == "" {
			t.Error(language)
		}
	}
	if marks["reported"] == "" {
		t.Error("no colour")
	}
}
