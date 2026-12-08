package notify

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	viyv1 "github.com/Vide0Master/viy/gen/viy/v1"
	"github.com/Vide0Master/viy/internal/aggregator/db"
	"github.com/Vide0Master/viy/internal/aggregator/monitor"
	"github.com/Vide0Master/viy/internal/aggregator/notify/telegramtest"
)

const chat = -100

type env struct {
	t       *testing.T
	db      *db.DB
	tg      *telegramtest.Fake
	mon     *monitor.Monitor
	n       *Notifier
	now     time.Time
	online  bool
	service db.Service
}

func (e *env) check(err error) {
	e.t.Helper()
	if err != nil {
		e.t.Fatal(err)
	}
}

// blank is a database with Games / Minecraft in it and nothing bound.
func blank(t *testing.T) *env {
	t.Helper()
	ctx := context.Background()
	e := &env{t: t, tg: telegramtest.New(t), now: time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC), online: true}
	var err error
	e.db, err = db.Open(filepath.Join(t.TempDir(), "viy.db"))
	e.check(err)
	t.Cleanup(func() { _ = e.db.Close() })
	_, err = e.db.CreateAgent(ctx, "alpha")
	e.check(err)
	group := db.Group{Name: "Games"}
	e.check(e.db.SaveGroup(ctx, &group))
	e.service = e.add("Minecraft", group.ID)
	e.start()
	return e
}

func (e *env) add(name string, group int64) db.Service {
	e.t.Helper()
	s := db.Service{Name: name, Group: group, Rule: "all",
		Checks: []db.Check{{Type: "tcp", Target: "secret.host:25565", Agent: "alpha", Interval: 10, Timeout: 2}}}
	e.check(e.db.SaveService(context.Background(), &s))
	return s
}

func (e *env) load() {
	e.t.Helper()
	ctx := context.Background()
	defs, err := e.db.Statuses(ctx)
	e.check(err)
	groups, err := e.db.Groups(ctx)
	e.check(err)
	services, err := e.db.Services(ctx)
	e.check(err)
	e.mon.Load(defs, groups, services)
}

// start is the aggregator coming up: an empty monitor and a notifier on the same database.
func (e *env) start() {
	e.t.Helper()
	now := func() time.Time { return e.now }
	e.mon = monitor.New(now)
	e.load()
	var err error
	e.n, err = New(context.Background(), Options{DB: e.db, Now: now, BaseURL: e.tg.URL(),
		Snapshot: func() monitor.Snapshot { return e.mon.Snapshot(map[string]bool{"alpha": e.online}) }})
	e.check(err)
}

// feed gives every service one result, ten seconds after the last.
func (e *env) feed(ok bool, ms uint32) {
	e.t.Helper()
	e.now = e.now.Add(10 * time.Second)
	services, err := e.db.Services(context.Background())
	e.check(err)
	for _, s := range services {
		c := s.Checks[0]
		e.mon.Report("alpha", []*viyv1.CheckResult{{Id: c.ID, Revision: c.Revision, UnixMs: e.now.UnixMilli(), Ok: ok, LatencyMs: ms}}, 0)
	}
}

func (e *env) report(ok bool, ms uint32, times int) {
	for range times {
		e.feed(ok, ms)
		e.n.Step(context.Background())
	}
}

func (e *env) wait(d time.Duration) {
	for range int(d / time.Second) {
		e.now = e.now.Add(time.Second)
		e.n.Step(context.Background())
	}
}

// bound is blank with working services and a chat that has just been bound.
func bound(t *testing.T) *env {
	t.Helper()
	e := blank(t)
	for range 3 {
		e.feed(true, 10)
	}
	e.bind(chat, seed(e.n.o.Snapshot()))
	return e
}

func (e *env) bind(to int64, sent map[int64]int64) {
	e.t.Helper()
	e.check(e.n.bind(context.Background(), db.Telegram{Token: telegramtest.Token, ChatID: to, Language: "ru"}, sent))
}

func (e *env) sent(want ...string) {
	e.t.Helper()
	var got []string
	for _, s := range e.tg.Sent() {
		got = append(got, s.Text)
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		e.t.Fatalf("sent %q, want %q", got, want)
	}
}

const (
	isDown = "‼️ Games / Minecraft — Не работает"
	isUp   = "🟩 Games / Minecraft — Работает"
	isSlow = "⚠️ Games / Minecraft — Медленно"
	isLost = "❓ Games / Minecraft — Нет данных"
)

func TestDownAndRecovery(t *testing.T) {
	e := bound(t)
	e.report(true, 10, 3)
	e.sent()
	e.report(false, 0, 5)
	e.sent(isDown)
	e.report(true, 10, 3)
	e.sent(isDown, isUp)
}

func TestSilentAfterRestart(t *testing.T) {
	for name, result := range map[string]struct {
		ok bool
		ms uint32
	}{"up": {true, 10}, "down": {false, 0}, "slow": {true, 900}} {
		t.Run(name, func(t *testing.T) {
			e := bound(t)
			e.report(result.ok, result.ms, 4)
			before := len(e.tg.Sent())
			e.start()
			e.wait(time.Second)
			e.report(result.ok, result.ms, 5)
			if got := e.tg.Sent(); len(got) != before {
				t.Fatalf("%+v", got)
			}
		})
	}
}

func TestSlow(t *testing.T) {
	e := bound(t)
	e.report(true, 900, 4)
	e.sent(isSlow)
}

func TestNewService(t *testing.T) {
	e := blank(t)
	e.bind(chat, nil)
	e.report(true, 10, 5)
	e.sent()
	if got, _ := e.db.Notified(context.Background()); len(got) != 1 {
		t.Fatal(got)
	}
	e = blank(t)
	e.bind(chat, nil)
	e.report(false, 0, 4)
	e.sent(isDown)
}

func TestNoDataFromLostAgent(t *testing.T) {
	e := bound(t)
	e.online = false
	e.wait(59 * time.Second)
	e.sent()
	e.wait(3 * time.Second)
	e.sent(isLost)
	e.wait(5 * time.Minute)
	e.sent(isLost)
}

func TestNoDataWhileCollecting(t *testing.T) {
	e := bound(t)
	e.start()
	e.wait(90 * time.Second)
	e.sent()
	e.wait(5 * time.Second)
	e.sent(isLost)
}

func TestRevertedIsNotSent(t *testing.T) {
	e := bound(t)
	e.tg.Fail("sendMessage", `{"ok":false,"error_code":429,"description":"slow down","parameters":{"retry_after":300}}`)
	e.report(false, 0, 3)
	e.report(true, 10, 40) // past the end of the pause, with results still coming
	e.sent()
}

func TestRetry(t *testing.T) {
	broken := `{"ok":false,"error_code":500,"description":"broken"}`
	e := bound(t)
	e.tg.Fail("sendMessage", broken)
	e.tg.Fail("sendMessage", broken)
	e.report(false, 0, 3) // the first attempt
	e.wait(time.Second)   // the second, after 1 s
	calls := func(want int) {
		t.Helper()
		if got := e.tg.Calls("sendMessage"); got != want {
			t.Fatalf("%d calls, want %d", got, want)
		}
	}
	calls(2)
	e.wait(time.Second)
	calls(2)
	e.wait(time.Second)
	calls(3)
	e.sent(isDown)

	e = bound(t)
	e.tg.Fail("sendMessage", `{"ok":false,"error_code":429,"description":"slow down","parameters":{"retry_after":600}}`)
	e.report(false, 0, 3)
	e.wait(599 * time.Second)
	calls(1)
	e.wait(2 * time.Second)
	calls(2)
}

func TestMigration(t *testing.T) {
	e := bound(t)
	e.tg.Fail("sendMessage", `{"ok":false,"error_code":400,"description":"upgraded","parameters":{"migrate_to_chat_id":-1007}}`)
	e.report(false, 0, 3)
	e.wait(2 * time.Second)
	if got := e.tg.Sent(); len(got) != 1 || got[0].Chat != -1007 {
		t.Fatalf("%+v", got)
	}
	if saved, _ := e.db.Telegram(context.Background()); saved.ChatID != -1007 {
		t.Fatalf("%+v", saved)
	}
}

func TestChangeDuringSend(t *testing.T) {
	e := bound(t)
	for range 3 {
		e.feed(false, 0)
	}
	entered, release := e.tg.Hold("sendMessage")
	done := make(chan struct{})
	go func() {
		defer close(done)
		e.n.Step(context.Background())
	}()
	<-entered
	e.bind(-200, nil)
	release()
	<-done
	if got, _ := e.db.Notified(context.Background()); len(got) != 0 {
		t.Fatal("recorded for the new chat:", got)
	}
}

func TestChangesTogetherMakeOneMessage(t *testing.T) {
	e := blank(t)
	e.add("Second", 0)
	e.load()
	e.bind(chat, nil)
	for range 3 {
		e.feed(false, 0)
	}
	e.wait(5 * time.Second)
	e.sent(isDown + "\n‼️ Second — Не работает")
	if got, _ := e.db.Notified(context.Background()); len(got) != 2 {
		t.Fatal(got)
	}
}

func (e *env) edited(want ...string) {
	e.t.Helper()
	var got []string
	for _, s := range e.tg.Edited() {
		got = append(got, s.Text)
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		e.t.Fatalf("edited %q, want %q", got, want)
	}
}

// The outage message learns that it is over, and the recovery still rings.
func TestRecoveryMarksTheOutageMessage(t *testing.T) {
	e := blank(t)
	e.add("Second", 0)
	e.load()
	e.bind(chat, nil)
	e.report(false, 0, 3)
	both := isDown + "\n‼️ Second — Не работает"
	e.sent(both)
	e.start() // the card survives a restart
	services, err := e.db.Services(context.Background())
	e.check(err)
	recover := func(i int) {
		for range 3 {
			e.now = e.now.Add(10 * time.Second)
			for j, s := range services {
				c := s.Checks[0]
				e.mon.Report("alpha", []*viyv1.CheckResult{{Id: c.ID, Revision: c.Revision, UnixMs: e.now.UnixMilli(), Ok: j <= i}}, 0)
			}
			e.n.Step(context.Background())
		}
	}
	recover(0)
	recover(0) // a minute passes for the second one
	first := isDown + " → ✅ восстановлено через 0 мин\n‼️ Second — Не работает"
	e.sent(both, isUp)
	e.edited(first)
	recover(1)
	e.sent(both, isUp, "🟩 Second — Работает")
	e.edited(first, isDown+" → ✅ восстановлено через 0 мин\n‼️ Second — Не работает → ✅ восстановлено через 1 мин")
	if got := e.tg.Edited(); got[0].ID != e.tg.Sent()[0].ID || got[0].Chat != chat {
		t.Fatalf("%+v", got)
	}
	recover(1)
	if len(e.tg.Edited()) != 2 {
		t.Fatal(e.tg.Edited())
	}
}

func TestText(t *testing.T) {
	e := blank(t)
	ctx := context.Background()
	alone := e.add("Alone", 0)
	defs, _ := e.db.Statuses(ctx)
	custom := defs[0]
	custom.ID, custom.Builtin, custom.Name = 0, "", "Broken"
	custom.Translations = map[string]string{"uk": "Серйозна несправність"}
	e.check(e.db.SaveStatus(ctx, &custom))
	e.load()
	for range 3 {
		e.feed(false, 0)
	}
	s := e.n.o.Snapshot()
	for _, state := range s.Services {
		got := text(s, state, "uk")
		want := "‼️ Games / Minecraft — Серйозна несправність"
		if state.ID == alone.ID {
			want = "‼️ Alone — Серйозна несправність"
		}
		if got != want || strings.Contains(got, "secret") || strings.Contains(got, "alpha") {
			t.Fatalf("%q", got)
		}
		if en := text(s, state, "en"); !strings.HasSuffix(en, "— Broken") {
			t.Fatalf("%q", en)
		}
	}
}
