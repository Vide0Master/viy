package issues

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Vide0Master/viy/internal/aggregator/db"
	"github.com/Vide0Master/viy/internal/aggregator/hub"
	"github.com/Vide0Master/viy/internal/aggregator/metrics"
)

var ctx = context.Background()

func kinds(list []Issue) string {
	var s []string
	for _, i := range list {
		s = append(s, strings.TrimSuffix(i.Kind+":"+i.Subject, ":"))
	}
	return strings.Join(s, " ")
}

func TestWhatIsToldAndWhen(t *testing.T) {
	now := time.Unix(1000000, 0)
	var told []string
	var refuse error
	b := &Board{Now: func() time.Time { return now }, Tell: func(_ context.Context, opened, closed []Issue) error {
		if refuse == nil {
			told = append(told, kinds(opened)+"/"+kinds(closed))
		}
		return refuse
	}}
	var nobody *Board
	nobody.Report("mail", "", errors.New("no board, no harm"))

	b.Report("backup", "", errors.New("disk full"))
	b.Step(ctx)
	if list := b.List(ctx); kinds(list) != "backup" || list[0].Detail != "disk full" || !list[0].Since.Equal(now) {
		t.Fatalf("%+v", list)
	}
	if told != nil {
		t.Fatal("told at once", told)
	}
	now, refuse = now.Add(patience), errors.New("Telegram is away")
	b.Step(ctx)
	refuse = nil
	b.Step(ctx)
	b.Step(ctx)
	b.Report("backup", "", nil)
	b.Step(ctx)
	if strings.Join(told, "|") != "backup/|/backup" {
		t.Fatal(told)
	}
	// One that passes before its time is never mentioned.
	b.Report("push", "", errors.New("x"))
	b.Step(ctx)
	b.Report("push", "", nil)
	now = now.Add(time.Hour)
	b.Step(ctx)
	if len(told) != 2 {
		t.Fatal(told)
	}
	// A failure nothing has repeated for a day is let go.
	b.Report("mail", "", errors.New("x"))
	now = now.Add(25 * time.Hour)
	if list := b.List(ctx); len(list) != 0 {
		t.Fatalf("%+v", list)
	}
}

func TestDerivedFromWhatIsKnown(t *testing.T) {
	now := time.Unix(1000000, 0)
	store := metrics.NewStore(5 * time.Minute)
	for s := 290; s >= 0; s -= 10 {
		at := now.Add(-time.Duration(s) * time.Second)
		store.Add("full", "host.mem.percent", metrics.Point{T: at, V: 95}, now)
		store.Add("full", "host.disk.percent", metrics.Point{T: at, V: 91}, now)
		// A peak is not a shortage of memory.
		store.Add("peak", "host.mem.percent", metrics.Point{T: at, V: float64(50 + 49*(s%20)/10)}, now)
	}
	agents := []hub.AgentStatus{
		{Name: "full", Online: true},
		{Name: "gone"},
		{Name: "loud", BlockedUntil: now.Add(time.Minute)},
		{Name: "moved", Refused: "10.0.0.9", RefusedAt: now},
		{Name: "peak", Online: true, SettingsError: "cannot connect"},
	}
	s := Sources{Agents: func() []hub.AgentStatus { return agents }, Series: store.Series, Started: now.Add(-time.Hour),
		Limits:   func(context.Context) (db.Limits, error) { return db.Limits{Disk: 90, Memory: 90}, nil },
		Telegram: func() string { return "conflict" }}
	want := "memory:full disk:full agentOffline:gone agentBlocked:loud agentAddress:moved agentSettings:peak telegram"
	if got := kinds(s.derive(ctx, now, &sync.Map{})); got != want {
		t.Fatal(got)
	}
	// Just started, nobody has had the time to connect.
	s.Started, agents = now, []hub.AgentStatus{{Name: "gone"}}
	s.Telegram = func() string { return "" }
	if got := kinds(s.derive(ctx, now, &sync.Map{})); got != "" {
		t.Fatal(got)
	}
}

func TestProcessorBusyForLongAndAnotherVersion(t *testing.T) {
	now := time.Unix(1000000, 0)
	store := metrics.NewStore(5 * time.Minute)
	busy := 97.0
	b := &Board{Now: func() time.Time { return now }, Sources: Sources{Series: store.Series, Version: "1.2.0+abc1234.release",
		Agents: func() []hub.AgentStatus {
			return []hub.AgentStatus{
				{Name: "hot", Online: true, Version: "1.2.0+abc1234.dev"},
				{Name: "old", Online: true, Version: "1.1.0+0000000.dev"},
			}
		},
		Limits: func(context.Context) (db.Limits, error) { return db.Limits{CPU: 90}, nil }}}
	run := func(d time.Duration) string {
		for range int(d / (10 * time.Second)) {
			now = now.Add(10 * time.Second)
			store.Add("hot", "host.cpu.percent", metrics.Point{T: now, V: busy}, now)
			b.List(ctx)
		}
		return kinds(b.List(ctx))
	}
	if got := run(14 * time.Minute); got != "agentVersion:old" {
		t.Fatal(got)
	}
	if got := run(2 * time.Minute); got != "agentVersion:old cpu:hot" {
		t.Fatal(got)
	}
	// Having rested, it has to be busy for as long again.
	busy = 5
	run(6 * time.Minute)
	busy = 97
	if got := run(10 * time.Minute); got != "agentVersion:old" {
		t.Fatal(got)
	}
}
