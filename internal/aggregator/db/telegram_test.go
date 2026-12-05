package db

import (
	"context"
	"maps"
	"path/filepath"
	"testing"
)

func TestTelegramRoundTrip(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "viy.db")
	d := open(t, path)
	if got, err := d.Telegram(ctx); err != nil || got != (Telegram{Language: "en"}) {
		t.Fatalf("%+v %v", got, err)
	}
	want := Telegram{Token: "1:abc", Bot: "bot", ChatID: -100, ThreadID: 7, Chat: "Home", Language: "ru"}
	if err := d.SaveTelegram(ctx, want); err != nil {
		t.Fatal(err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	if got, err := open(t, path).Telegram(ctx); err != nil || got != want {
		t.Fatalf("%+v %v", got, err)
	}
}

func addService(t *testing.T, d *DB, name string) int64 {
	t.Helper()
	s := Service{Name: name, Rule: "all", Checks: []Check{{Type: "tcp", Target: "h:1", Interval: 10, Timeout: 2}}}
	if err := d.SaveService(context.Background(), &s); err != nil {
		t.Fatal(err)
	}
	return s.ID
}

func notified(t *testing.T, d *DB, want map[int64]int64) {
	t.Helper()
	got, err := d.Notified(context.Background())
	if err != nil || !maps.Equal(got, want) {
		t.Fatalf("%v %v, want %v", got, err, want)
	}
}

func TestNotified(t *testing.T) {
	ctx := context.Background()
	d := temp(t)
	a, b := addService(t, d, "a"), addService(t, d, "b")
	notified(t, d, map[int64]int64{})
	for _, id := range []int64{1, 3} {
		if err := d.SetNotified(ctx, a, id); err != nil {
			t.Fatal(err)
		}
	}
	notified(t, d, map[int64]int64{a: 3})
	if err := d.BindTelegram(ctx, Telegram{ChatID: 5, Language: "en"}, map[int64]int64{b: 0}); err != nil {
		t.Fatal(err)
	}
	notified(t, d, map[int64]int64{b: 0})
	if got, _ := d.Telegram(ctx); got.ChatID != 5 {
		t.Fatalf("%+v", got)
	}
}

func TestNotifiedForgetsDeletedService(t *testing.T) {
	ctx := context.Background()
	d := temp(t)
	a := addService(t, d, "a")
	if err := d.SetNotified(ctx, a, 1); err != nil {
		t.Fatal(err)
	}
	if err := d.DeleteService(ctx, a); err != nil {
		t.Fatal(err)
	}
	notified(t, d, map[int64]int64{})
	if err := d.SetNotified(ctx, a, 1); err != nil {
		t.Fatal(err)
	}
	if err := d.BindTelegram(ctx, Telegram{Language: "en"}, map[int64]int64{a: 1}); err != nil {
		t.Fatal(err)
	}
	notified(t, d, map[int64]int64{})
}
