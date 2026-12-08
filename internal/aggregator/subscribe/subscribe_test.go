package subscribe

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Vide0Master/viy/internal/aggregator/db"
	"github.com/Vide0Master/viy/internal/aggregator/mailer"
)

type world struct {
	*Service
	d       *db.DB
	now     time.Time
	letters chan mailer.Letter
	broken  bool
}

var ctx = context.Background()

func setup(t *testing.T) *world {
	t.Helper()
	d, err := db.Open(filepath.Join(t.TempDir(), "viy.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	w := &world{d: d, now: time.Unix(1_800_000_000, 0), letters: make(chan mailer.Letter, 16)}
	w.Service = New(Options{DB: d, Now: func() time.Time { return w.now }, Send: func(_ context.Context, _ db.Mail, l mailer.Letter) error {
		if w.broken {
			return errors.New("421 later")
		}
		w.letters <- l
		return nil
	}})
	must(t, d.SaveMail(ctx, db.Mail{Server: "smtp.example.com", Port: 587, Security: "starttls", From: "viy@example.com",
		PageURL: "https://status.example.com", Subscriptions: true}))
	return w
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func (w *world) letter(t *testing.T) mailer.Letter {
	t.Helper()
	select {
	case l := <-w.letters:
		return l
	case <-time.After(5 * time.Second):
		t.Fatal("no letter")
		return mailer.Letter{}
	}
}

// follow subscribes an address and presses the button of the letter.
func (w *world) follow(t *testing.T, kind string, id int64, email string) {
	t.Helper()
	must(t, w.Ask(ctx, kind, id, email, "en"))
	l := w.letter(t)
	_, token, found := strings.Cut(l.Text, "/subscription#confirm:")
	if !found || l.To != email {
		t.Fatal(l)
	}
	token, _, _ = strings.Cut(token, "\n")
	_, err := w.d.Confirm(ctx, token)
	must(t, err)
}

func (w *world) step(t *testing.T, want ...string) {
	t.Helper()
	w.now = w.now.Add(time.Second)
	must(t, w.Step(ctx))
	if len(want) == 0 {
		if len(w.letters) != 0 {
			t.Fatal("a letter nobody was owed: ", (<-w.letters).Text)
		}
		return
	}
	l := w.letter(t)
	for _, s := range want {
		if !strings.Contains(l.Subject+"\n"+l.Text, s) {
			t.Fatalf("no %q in %q: %q", s, l.Subject, l.Text)
		}
	}
}

func (w *world) followers(t *testing.T) int {
	t.Helper()
	var n int
	must(t, w.d.SQL.QueryRow(`SELECT count(*) FROM subscribers`).Scan(&n))
	return n
}

func TestIncidentUpdatesReachFollowersUntilResolved(t *testing.T) {
	w := setup(t)
	i := db.Incident{Title: "Disk <b>"}
	must(t, w.d.CreateIncident(ctx, &i, db.Update{At: w.now.Unix(), Stage: "investigating", Text: "looking"}))
	w.follow(t, "incident", i.ID, "a@example.org")
	w.step(t) // what was known at subscribing is not repeated
	must(t, w.d.AddUpdate(ctx, i.ID, db.Update{At: w.now.Unix(), Stage: "identified", Text: "<script>"}))
	w.now = w.now.Add(time.Second)
	must(t, w.Step(ctx))
	l := w.letter(t)
	if l.Subject != "Viy — incident «Disk <b>»" || strings.Contains(l.HTML, "<script>") || !strings.Contains(l.HTML, "&lt;script&gt;") ||
		!strings.Contains(l.Text, "/subscription#unsubscribe:") {
		t.Fatal(l)
	}
	w.broken = true
	must(t, w.d.AddUpdate(ctx, i.ID, db.Update{At: w.now.Unix(), Stage: "resolved", Text: "mended"}))
	w.step(t)
	w.broken = false
	w.step(t) // not before the pause is over
	w.now = w.now.Add(time.Hour)
	w.step(t, "Resolved", "mended")
	if w.followers(t) != 0 {
		t.Fatal("the address stayed")
	}
	if err := w.Ask(ctx, "incident", i.ID, "b@example.org", "en"); !errors.Is(err, db.ErrNotFound) {
		t.Fatal(err)
	}
}

func TestAskingAgainAndUnconfirmed(t *testing.T) {
	w := setup(t)
	i := db.Incident{Title: "Disk"}
	must(t, w.d.CreateIncident(ctx, &i, db.Update{At: w.now.Unix(), Stage: "investigating"}))
	must(t, w.Ask(ctx, "incident", i.ID, "a@example.org", "ru"))
	w.letter(t)
	must(t, w.Ask(ctx, "incident", i.ID, "a@example.org", "ru")) // too soon for another letter
	other := db.Incident{Title: "Net"}
	must(t, w.d.CreateIncident(ctx, &other, db.Update{At: w.now.Unix(), Stage: "investigating"}))
	w.follow(t, "incident", other.ID, "a@example.org") // another event is not held back
	must(t, w.d.DeleteIncident(ctx, other.ID))
	must(t, w.d.AddUpdate(ctx, i.ID, db.Update{At: w.now.Unix(), Stage: "monitoring"}))
	w.step(t) // unconfirmed hear nothing
	w.now = w.now.Add(25 * time.Hour)
	w.step(t)
	if w.followers(t) != 0 {
		t.Fatal("unconfirmed stayed")
	}
}

func TestMaintenanceLetters(t *testing.T) {
	w := setup(t)
	service := db.Service{Name: "s", Rule: "all", View: "history", Checks: []db.Check{{Type: "tcp", Target: "a:1", Agent: "x", Interval: 60, Timeout: 5}}}
	_, err := w.d.CreateAgent(ctx, "x")
	must(t, err)
	must(t, w.d.SaveService(ctx, &service))
	start := w.now.Unix() + 3600
	m := db.Maintenance{Title: "New disk", Description: "swapping", Start: start, Services: []db.Affected{{ID: service.ID}},
		Deadlines: []db.Deadline{{At: start + 600}, {At: start + 1200, Message: "longer than hoped"}}}
	must(t, w.d.SaveMaintenance(ctx, &m))
	w.follow(t, "maintenance", m.ID, "a@example.org")
	w.step(t)
	m.Start += 60
	must(t, w.d.SaveMaintenance(ctx, &m))
	w.step(t, "Viy — maintenance «New disk»", "The time has changed")
	w.now = time.Unix(m.Start, 0)
	w.step(t, "Work has started", "swapping")
	w.now = time.Unix(start+700, 0)
	w.step(t, "longer than hoped")
	w.step(t)
	w.now = time.Unix(start+1300, 0)
	w.step(t, "Work is finished")
	if w.followers(t) != 0 {
		t.Fatal("the address stayed")
	}

	called := db.Maintenance{Title: "Later", Description: "d", Start: w.now.Unix() + 3600, Services: m.Services}
	must(t, w.d.SaveMaintenance(ctx, &called))
	w.follow(t, "maintenance", called.ID, "b@example.org")
	must(t, w.d.DeleteMaintenance(ctx, called.ID))
	w.step(t, "Cancelled", "Later")

	must(t, w.d.SaveMaintenance(ctx, &db.Maintenance{Title: "Third", Description: "d", Start: w.now.Unix() + 3600, Services: m.Services}))
	w.now = w.now.Add(time.Hour) // another letter to this address is allowed
	w.follow(t, "maintenance", 3, "b@example.org")
	must(t, w.d.DeleteMail(ctx))
	if w.followers(t) != 0 {
		t.Fatal("addresses outlived the mail settings")
	}
}
