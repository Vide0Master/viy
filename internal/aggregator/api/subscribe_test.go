package api

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Vide0Master/viy/internal/aggregator/db"
	"github.com/Vide0Master/viy/internal/aggregator/mailer"
	"github.com/Vide0Master/viy/internal/aggregator/subscribe"
)

func TestFollowingAnIncidentByMail(t *testing.T) {
	letters := make(chan mailer.Letter, 8)
	e := setupWith(t, func(o *Options) {
		o.Subscribe = subscribe.New(subscribe.Options{DB: o.DB, Send: func(_ context.Context, _ db.Mail, l mailer.Letter) error {
			letters <- l
			return nil
		}})
	})
	e.register(t)
	e.expect(t, "POST", "/api/incidents", `{"title":"Disk","services":[],"stage":"investigating"}`, 201, "")
	ask := `{"kind":"incident","id":1,"email":"A@Example.org","language":"ru"}`
	// Off until the administrator turns it on.
	e.expect(t, "PUT", "/api/mail", mailBody, 200, `"subscriptions":false`)
	e.expect(t, "GET", "/api/public", "", 200, `"subscriptions":false`)
	e.expect(t, "POST", "/api/subscribe", ask, 404, "")
	e.expect(t, "PUT", "/api/mail", strings.Replace(mailBody, "{", `{"subscriptions":true,"name":"Home lab",`, 1), 200, `"name":"Home lab"`)
	e.expect(t, "POST", "/api/logout", "", 204, "")
	e.expect(t, "GET", "/api/public", "", 200, `"subscriptions":true`)
	e.expect(t, "POST", "/api/subscribe", `{"kind":"incident","id":1,"email":"no"}`, 400, `"email"`)
	e.expect(t, "POST", "/api/subscribe", ask, 204, "")
	var token string
	select {
	case l := <-letters:
		_, token, _ = strings.Cut(l.Text, "/subscription#confirm:")
		token, _, _ = strings.Cut(token, "\n")
		if l.To != "a@example.org" || token == "" {
			t.Fatal(l)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no letter")
	}
	e.expect(t, "POST", "/api/subscription/confirm", `{"token":"nobody"}`, 404, "")
	e.expect(t, "POST", "/api/subscription/confirm", `{"token":"`+token+`"}`, 200, `"title":"Disk"`)
	e.expect(t, "POST", "/api/subscribe", ask, 204, "") // the same answer for one already there
	e.expect(t, "POST", "/api/subscribe", ask, 204, "")
	e.expect(t, "POST", "/api/subscribe", ask, 204, "")
	e.expect(t, "POST", "/api/subscribe", ask, 429, "")
	e.expect(t, "POST", "/api/login", `{"email":"`+email+`","password":"`+password+`"}`, 204, "")
	e.expect(t, "GET", "/api/incidents", "", 200, `"followers":{"incident-1":1}`)
	e.expect(t, "POST", "/api/subscription/unsubscribe", `{"token":"`+token+`"}`, 200, "")
	e.expect(t, "GET", "/api/incidents", "", 200, `"followers":{}`)
}
