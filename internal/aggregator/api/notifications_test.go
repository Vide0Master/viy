package api

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"os"
	"strings"
	"testing"

	"github.com/Vide0Master/viy/internal/aggregator/notify"
	"github.com/Vide0Master/viy/internal/aggregator/notify/telegramtest"
)

var telegramRoutes = []struct{ method, path string }{
	{"GET", "/api/telegram"}, {"PUT", "/api/telegram/token"}, {"DELETE", "/api/telegram/token"},
	{"PUT", "/api/telegram/language"}, {"POST", "/api/telegram/bind"}, {"POST", "/api/telegram/test"},
	{"DELETE", "/api/telegram/chat"},
}

const tokenBody = `{"token":"` + telegramtest.Token + `"}`

func (e *env) telegramView(t *testing.T, method, path, body string) (notify.View, string) {
	t.Helper()
	res, got := e.do(t, method, path, body)
	var v notify.View
	if res.StatusCode != 200 || res.Header.Get("Cache-Control") != "no-store" || json.Unmarshal([]byte(got), &v) != nil {
		t.Fatalf("%s %s: %d %s", method, path, res.StatusCode, got)
	}
	return v, got
}

func TestTelegramNeedsSession(t *testing.T) {
	e := setup(t)
	e.register(t)
	e.expect(t, "POST", "/api/logout", "", 204, "")
	for _, r := range telegramRoutes {
		e.expect(t, r.method, r.path, tokenBody, 401, `"unauthorized"`)
	}
	if e.telegram.Calls("getMe") != 0 {
		t.Fatal("a visitor reached Telegram")
	}
}

func TestTelegramFlow(t *testing.T) {
	e := setup(t)
	e.register(t)
	e.expect(t, "POST", "/api/telegram/bind", "", 409, `"no_token"`)
	e.expect(t, "PUT", "/api/telegram/token", `{"token":"junk"}`, 400, `"bad_token"`)
	if v, _ := e.telegramView(t, "PUT", "/api/telegram/token", tokenBody); v.Bot != "viy_test_bot" {
		t.Fatalf("%+v", v)
	}
	e.expect(t, "POST", "/api/telegram/test", "", 409, `"no_chat"`)
	e.expect(t, "PUT", "/api/telegram/language", `{"language":"de"}`, 400, `"language"`)
	if v, _ := e.telegramView(t, "PUT", "/api/telegram/language", `{"language":"ru"}`); v.Language != "ru" {
		t.Fatalf("%+v", v)
	}
	v, _ := e.telegramView(t, "POST", "/api/telegram/bind", "")
	e.telegram.Push(`{"message":{"text":"/bind ` + v.Code + `","chat":{"id":-100,"title":"Home"}}}`)
	e.options.Notify.Step(context.Background())
	if v, _ := e.telegramView(t, "GET", "/api/telegram", ""); v.Chat != "Home" {
		t.Fatalf("%+v", v)
	}
	e.telegramView(t, "POST", "/api/telegram/test", "")
	if got := e.telegram.Sent(); len(got) != 2 {
		t.Fatalf("%+v", got)
	}
	e.telegram.Fail("sendMessage", `{"ok":false,"error_code":403,"description":"kicked"}`)
	e.expect(t, "POST", "/api/telegram/test", "", 502, `"telegram"`)
	if v, _ := e.telegramView(t, "DELETE", "/api/telegram/chat", ""); v.Chat != "" || !v.HasToken {
		t.Fatalf("%+v", v)
	}
	if v, _ := e.telegramView(t, "DELETE", "/api/telegram/token", ""); v.HasToken {
		t.Fatalf("%+v", v)
	}
}

func TestTokenNeverLeaves(t *testing.T) {
	e := setup(t)
	e.register(t)
	var logged bytes.Buffer
	log.SetOutput(&logged)
	defer log.SetOutput(os.Stderr)
	secret := strings.Split(telegramtest.Token, ":")[1]
	answers := []string{}
	do := func(method, path, body string) {
		_, got := e.do(t, method, path, body)
		answers = append(answers, got)
	}
	do("PUT", "/api/telegram/token", tokenBody)
	v, _ := e.telegramView(t, "POST", "/api/telegram/bind", "")
	e.telegram.Push(`{"message":{"text":"/bind ` + v.Code + `","chat":{"id":-100,"title":"Home"}}}`)
	e.options.Notify.Step(context.Background())
	e.telegram.Close() // Telegram is unreachable from here on
	do("POST", "/api/telegram/test", "")
	do("GET", "/api/telegram", "")
	do("GET", "/api/public", "")
	do("GET", "/api/config", "")
	do("PUT", "/api/telegram/token", tokenBody)
	do("GET", "/api/telegram", "")
	all := strings.Join(answers, "\n") + logged.String()
	if !strings.Contains(logged.String(), "notifications:") || !strings.Contains(all, "***") || strings.Contains(all, secret) {
		t.Fatal(all)
	}
}
