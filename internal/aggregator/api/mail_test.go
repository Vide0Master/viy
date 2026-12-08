package api

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Vide0Master/viy/internal/aggregator/db"
	"github.com/Vide0Master/viy/internal/aggregator/mailer"
)

type letter struct{ to, subject, body string }

const mailBody = `{"server":"smtp.example.com","port":587,"security":"starttls","login":"viy@example.com","password":"smtp-secret","from":"viy@example.com","pageUrl":"https://status.example.com"}`

// mailed is a setup whose mail is caught instead of sent.
func mailed(t *testing.T) (*env, chan letter) {
	t.Helper()
	letters := make(chan letter, 4)
	e := setupWith(t, func(o *Options) {
		o.SendMail = func(_ context.Context, m db.Mail, to, subject, body string) error {
			if m.Server == "broken.example.com" {
				return errors.New("535 authentication failed")
			}
			letters <- letter{to, subject, body}
			return nil
		}
		o.DetectMail = func(context.Context, string) (mailer.Found, bool, error) {
			return mailer.Found{Server: "smtp.found.net", Port: 465, Security: "tls", Login: "a@found.net", Source: "srv"}, true, nil
		}
	})
	e.register(t)
	return e, letters
}

func receive(t *testing.T, letters chan letter) letter {
	t.Helper()
	select {
	case l := <-letters:
		return l
	case <-time.After(5 * time.Second):
		t.Fatal("no letter")
		return letter{}
	}
}

func TestMailSettingsKeepThePasswordIn(t *testing.T) {
	e, letters := mailed(t)
	e.expect(t, "POST", "/api/mail/test", "", 409, `"no_mail"`)
	e.expect(t, "PUT", "/api/mail", mailBody, 200, `"hasPassword":true`)
	if got := e.expect(t, "GET", "/api/mail", "", 200, `"server":"smtp.example.com"`); strings.Contains(got, "smtp-secret") {
		t.Fatal(got)
	}
	e.expect(t, "POST", "/api/mail/test", "", 204, "")
	if l := receive(t, letters); l.to != email {
		t.Fatal(l)
	}
	e.expect(t, "PUT", "/api/mail", strings.Replace(mailBody, "smtp.example.com", "broken.example.com", 1), 200, "")
	e.expect(t, "POST", "/api/mail/test", "", 502, "535 authentication failed")
	e.expect(t, "POST", "/api/mail/detect", `{"email":"a@found.net"}`, 200, `"server":"smtp.found.net"`)
	e.expect(t, "DELETE", "/api/mail", "", 200, `"server":""`)
	e.expect(t, "POST", "/api/logout", "", 204, "")
	for _, route := range []string{"GET /api/mail", "PUT /api/mail", "DELETE /api/mail", "POST /api/mail/test", "POST /api/mail/detect"} {
		method, path, _ := strings.Cut(route, " ")
		e.expect(t, method, path, mailBody, 401, `"unauthorized"`)
	}
}

func TestForgottenPassword(t *testing.T) {
	e, letters := mailed(t)
	e.expect(t, "PUT", "/api/mail", mailBody, 200, "")
	e.expect(t, "POST", "/api/logout", "", 204, "")
	e.expect(t, "GET", "/api/state", "", 200, `"canReset":true`)
	// The same answer for anybody, and a letter only to the administrator.
	e.expect(t, "POST", "/api/password/forgot", `{"email":"stranger@example.com","language":"en"}`, 204, "")
	e.expect(t, "POST", "/api/password/forgot", `{"email":"`+email+`","language":"ru"}`, 204, "")
	l := receive(t, letters)
	_, token, found := strings.Cut(l.body, "https://status.example.com/admin/reset#")
	if l.to != email || !found || len(letters) != 0 {
		t.Fatalf("%+v", l)
	}
	token, _, _ = strings.Cut(token, "\n")
	e.expect(t, "POST", "/api/password/reset", `{"token":"no","password":"brand-new-password"}`, 401, `"bad_reset"`)
	e.expect(t, "POST", "/api/password/reset", `{"token":"`+token+`","password":"brand-new-password"}`, 204, "")
	e.expect(t, "POST", "/api/login", `{"email":"`+email+`","password":"brand-new-password"}`, 204, "")
}
