package notify

import (
	"fmt"
	"testing"

	"github.com/Vide0Master/viy/internal/aggregator/notify/telegramtest"
)

func TestTheAdministratorsOwnChat(t *testing.T) {
	e := blank(t)
	if err := e.n.SendAdmin(ctx, func(string) string { return "x" }); err != ErrNoChat {
		t.Fatal(err)
	}
	e.check(e.n.SetToken(ctx, telegramtest.Token))
	e.check(e.n.StartAdminBinding())
	v := e.n.View()
	if !v.ForAdmin || v.Code == "" {
		t.Fatalf("%+v", v)
	}
	// A group is read by others: the code is not taken there.
	e.say("message", "/bind "+v.Code, "")
	if got := e.n.View(); got.Admin != "" || got.Code == "" {
		t.Fatalf("%+v", got)
	}
	e.tg.Push(fmt.Sprintf(`{"message":{"text":"/bind %s","chat":{"id":77,"type":"private","username":"boss"}}}`, v.Code))
	e.wait(3e9)
	if got := e.n.View(); got.Admin != "@boss" || got.Chat != "" || got.Code != "" {
		t.Fatalf("%+v", got)
	}
	e.check(e.n.SendAdmin(ctx, func(language string) string { return "trouble " + language }))
	sent := e.tg.Sent()
	if len(sent) != 2 || sent[1].Chat != 77 || sent[1].Text != "trouble en" {
		t.Fatalf("%+v", sent)
	}
	// Binding and unbinding the status chat leaves it be.
	e.check(e.n.StartBinding())
	e.say("message", "/bind "+e.n.View().Code, "")
	e.check(e.n.Unbind(ctx))
	if got := e.n.View(); got.Admin != "@boss" {
		t.Fatalf("%+v", got)
	}
	if saved, _ := e.db.Telegram(ctx); saved.AdminID != 77 {
		t.Fatalf("%+v", saved)
	}
	e.check(e.n.UnbindAdmin(ctx))
	if got := e.n.View(); got.Admin != "" {
		t.Fatalf("%+v", got)
	}
}
