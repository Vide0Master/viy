package notify

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Vide0Master/viy/internal/aggregator/db"
	"github.com/Vide0Master/viy/internal/aggregator/notify/telegramtest"
)

var ctx = context.Background()

// withCode is blank with working services, a saved token and a code waiting.
func withCode(t *testing.T) (*env, string) {
	t.Helper()
	e := blank(t)
	for range 3 {
		e.feed(true, 10)
	}
	e.check(e.n.SetToken(ctx, " "+telegramtest.Token+" "))
	e.check(e.n.StartBinding())
	v := e.n.View()
	if v.Bot != "viy_test_bot" || !v.HasToken || len(v.Code) != 8 || v.CodeExpires == nil || !v.CodeExpires.Equal(e.now.Add(10*time.Minute)) {
		t.Fatalf("%+v", v)
	}
	return e, v.Code
}

func (e *env) say(kind, text, extra string) {
	e.tg.Push(fmt.Sprintf(`{%q:{"message_id":50,"text":%q,"chat":{"id":-100,"title":"Home"}%s}}`, kind, text, extra))
	e.wait(3 * time.Second)
}

func TestBind(t *testing.T) {
	e, code := withCode(t)
	e.say("message", "/bind "+code, "")
	if v := e.n.View(); v.Chat != "Home" || v.Code != "" || v.LastError != "" || v.Access != "ok" {
		t.Fatalf("%+v", v)
	}
	e.report(true, 10, 3)
	e.sent("✅ Viy will report status changes here.")
	// The command and the bot's own note are both taken away.
	if got := e.tg.Deleted(); len(got) != 2 || got[0].ID != 50 || got[1].ID != 1 || got[1].Chat != -100 {
		t.Fatalf("%+v", got)
	}
	if saved, _ := e.db.Telegram(ctx); saved.ChatID != -100 || saved.ThreadID != 0 {
		t.Fatalf("%+v", saved)
	}
	polls := e.tg.Calls("getUpdates")
	e.wait(time.Minute)
	if e.tg.Calls("getUpdates") != polls {
		t.Fatal("still reading messages")
	}
}

// A bot that may not delete messages still binds; the page says what it lacks.
func TestBindWithoutRightToDelete(t *testing.T) {
	e, code := withCode(t)
	e.tg.Fail("deleteMessage", `{"ok":false,"error_code":400,"description":"Bad Request: message can't be deleted"}`)
	e.say("message", "/bind "+code, "")
	if v := e.n.View(); v.Chat != "Home" || v.LastError != "" || v.Access != "noDelete" {
		t.Fatalf("%+v", v)
	}
	e.sent("✅ Viy will report status changes here.")
}

func TestBindRefusals(t *testing.T) {
	e := blank(t)
	e.check(e.n.SetToken(ctx, telegramtest.Token))
	e.wait(10 * time.Second)
	if e.tg.Calls("getUpdates") != 0 {
		t.Fatal("reading messages without a code")
	}
	e, code := withCode(t)
	for _, text := range []string{"/bind WRONG123", "/bind", code, "hello", "/start " + code, "/bind@other_bot " + code} {
		e.say("message", text, "")
	}
	e.wait(10 * time.Minute)
	polls := e.tg.Calls("getUpdates")
	e.say("message", "/bind "+code, "")
	if v := e.n.View(); v.Chat != "" || v.Code != "" || len(e.tg.Sent()) != 0 {
		t.Fatalf("%+v %+v", v, e.tg.Sent())
	}
	if e.tg.Calls("getUpdates") != polls {
		t.Fatal("reading messages after the code expired")
	}
}

func TestBindForms(t *testing.T) {
	for name, c := range map[string]struct {
		kind, command, extra string
		thread               int64
	}{
		"named":   {"message", "/bind@VIY_TEST_BOT %s", "", 0},
		"lower":   {"message", "/bind %s", "", 0},
		"channel": {"channel_post", "/bind %s", "", 0},
		"topic":   {"message", "/bind %s", `,"message_thread_id":7,"is_topic_message":true`, 7},
		"reply":   {"message", "/bind %s", `,"message_thread_id":7`, 0},
	} {
		t.Run(name, func(t *testing.T) {
			e, code := withCode(t)
			if name == "lower" {
				code = strings.ToLower(code)
			}
			e.say(c.kind, fmt.Sprintf(c.command, code), c.extra)
			saved, _ := e.db.Telegram(ctx)
			if got := e.tg.Sent(); saved.ChatID != -100 || saved.ThreadID != c.thread || len(got) != 1 || got[0].Thread != c.thread {
				t.Fatalf("%+v %+v", saved, got)
			}
		})
	}
}

func TestConflict(t *testing.T) {
	e, _ := withCode(t)
	e.tg.Fail("getUpdates", `{"ok":false,"error_code":409,"description":"Conflict: terminated by other getUpdates request"}`)
	e.wait(time.Second)
	if v := e.n.View(); v.LastError != "conflict" {
		t.Fatalf("%+v", v)
	}
	e.wait(4 * time.Second)
	if got := e.tg.Calls("getUpdates"); got != 1 {
		t.Fatal(got)
	}
	e.wait(2 * time.Second)
	if v := e.n.View(); v.LastError != "" {
		t.Fatalf("%+v", v)
	}
}

func TestToken(t *testing.T) {
	e := blank(t)
	for _, bad := range []string{"", "nope", "1:short", "123:abcdefghij/../x"} {
		if err := e.n.SetToken(ctx, bad); !errors.Is(err, ErrBadToken) {
			t.Fatal(bad, err)
		}
	}
	if e.tg.Calls("getMe") != 0 {
		t.Fatal("a malformed token was sent")
	}
	if err := e.n.SetToken(ctx, "999:abcdefghijklmnop"); !errors.Is(err, ErrBadToken) {
		t.Fatal(err)
	}
	e.tg.Fail("getMe", `{"ok":false,"error_code":500,"description":"broken"}`)
	if err := e.n.SetToken(ctx, telegramtest.Token); !errors.Is(err, ErrTelegram) || e.n.View().HasToken {
		t.Fatal(err)
	}
	if err := e.n.StartBinding(); !errors.Is(err, ErrNoToken) {
		t.Fatal(err)
	}
	var invalid db.Invalid
	if err := e.n.SetLanguage(ctx, "de"); !errors.As(err, &invalid) {
		t.Fatal(err)
	}
	e.check(e.n.SetLanguage(ctx, "uk"))
	e.check(e.n.SetToken(ctx, telegramtest.Token))
	again := func() {
		e.check(e.n.bind(ctx, db.Telegram{Token: telegramtest.Token, ChatID: 5, Chat: "Old", Language: "uk"}, nil))
	}
	again()
	e.check(e.n.SetToken(ctx, telegramtest.Token))
	if v := e.n.View(); v.Chat != "" || v.Language != "uk" {
		t.Fatalf("%+v", v)
	}
	again()
	e.check(e.n.Unbind(ctx))
	if v := e.n.View(); v.Chat != "" || !v.HasToken {
		t.Fatalf("%+v", v)
	}
	again()
	e.check(e.n.DeleteToken(ctx))
	if v := e.n.View(); v.Chat != "" || v.HasToken || v.Bot != "" || v.Language != "uk" {
		t.Fatalf("%+v", v)
	}
}

func TestTestMessage(t *testing.T) {
	e := blank(t)
	if err := e.n.Test(ctx); !errors.Is(err, ErrNoChat) {
		t.Fatal(err)
	}
	e.bind(chat, nil)
	e.tg.Fail("sendMessage", `{"ok":false,"error_code":403,"description":"bot was kicked `+telegramtest.Token+`"}`)
	err := e.n.Test(ctx)
	if v := e.n.View(); !errors.Is(err, ErrTelegram) || !strings.Contains(v.LastError, "kicked") || strings.Contains(v.LastError, "fake") {
		t.Fatalf("%v %+v", err, v)
	}
	e.check(e.n.Test(ctx))
	if v := e.n.View(); v.LastError != "" {
		t.Fatalf("%+v", v)
	}
	e.sent("Проверочное сообщение от Вия.")
}

func TestViewWhileTelegramHangs(t *testing.T) {
	e := bound(t)
	entered, release := e.tg.Hold("sendMessage")
	done := make(chan error, 1)
	go func() { done <- e.n.Test(ctx) }()
	<-entered
	seen := make(chan View)
	go func() { seen <- e.n.View() }()
	select {
	case <-seen:
	case <-time.After(time.Second):
		t.Error("the page waits for Telegram")
	}
	release()
	e.check(<-done)
}
