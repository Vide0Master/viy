package subscribe

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"syscall"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"

	"github.com/Vide0Master/viy/internal/aggregator/db"
)

// ErrGone says a browser's subscription no longer exists.
var ErrGone = errors.New("the push subscription is gone")

// Device is what a browser hands over to be written to.
type Device struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

// pushService says the host belongs to one of the browser makers' services:
// Google, Mozilla, Apple or Microsoft.
func pushService(host string) bool {
	return host == "fcm.googleapis.com" || slices.ContainsFunc([]string{".push.services.mozilla.com", ".push.apple.com", ".notify.windows.com"},
		func(domain string) bool { return strings.HasSuffix(host, domain) })
}

// Check accepts only what a browser would send: the visitor chooses the address
// the server will call, so it has to be a push service's. Anybody's own server
// could keep every other letter waiting.
func (d Device) Check() error {
	u, err := url.Parse(d.Endpoint)
	if err != nil || len(d.Endpoint) > 1000 || u.Scheme != "https" || !pushService(u.Hostname()) || u.User != nil || u.Port() != "" && u.Port() != "443" {
		return db.Invalid{Field: "endpoint"}
	}
	point, err1 := base64.RawURLEncoding.DecodeString(d.Keys.P256dh)
	auth, err2 := base64.RawURLEncoding.DecodeString(d.Keys.Auth)
	if err1 != nil || err2 != nil || len(point) != 65 || len(auth) != 16 {
		return db.Invalid{Field: "keys"}
	}
	return nil
}

var shared = netip.MustParsePrefix("100.64.0.0/10")

// public refuses addresses of this machine and of private networks.
func public(a netip.Addr) bool {
	a = a.Unmap()
	return a.IsGlobalUnicast() && !a.IsPrivate() && !shared.Contains(a)
}

// outside reaches only public addresses, whatever a name resolves to.
var outside = &http.Client{
	Timeout: 10 * time.Second,
	Transport: &http.Transport{DialContext: (&net.Dialer{Timeout: 10 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		a, err := netip.ParseAddrPort(address)
		if err != nil || !public(a.Addr()) {
			return errors.New("not a public address")
		}
		return nil
	}}).DialContext},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func sendPush(client webpush.HTTPClient) func(context.Context, db.Push, Device, []byte) error {
	return func(ctx context.Context, keys db.Push, to Device, message []byte) error {
		res, err := webpush.SendNotificationWithContext(ctx, message,
			&webpush.Subscription{Endpoint: to.Endpoint, Keys: webpush.Keys{P256dh: to.Keys.P256dh, Auth: to.Keys.Auth}},
			&webpush.Options{HTTPClient: client, VAPIDPublicKey: keys.Public, VAPIDPrivateKey: keys.Private,
				// Push services want to know whom to turn to about a sender.
				Subscriber: "https://github.com/Vide0Master/viy", TTL: 24 * 3600})
		if err != nil {
			// The error would carry the endpoint, which is as good as a password.
			var u *url.Error
			if errors.As(err, &u) {
				err = u.Err
			}
			return err
		}
		defer res.Body.Close()
		switch {
		case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone:
			return ErrGone
		case res.StatusCode/100 != 2:
			return fmt.Errorf("the push service answered %d", res.StatusCode)
		}
		return nil
	}
}

// NewPushKeys makes the pair that signs what the server sends.
func NewPushKeys() (db.Push, error) {
	private, public, err := webpush.GenerateVAPIDKeys()
	return db.Push{Public: public, Private: private}, err
}

// What a notification holds; web/public/sw.js shows it.
type notification struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	Icon  string `json:"icon,omitempty"`
	Tag   string `json:"tag"` // a newer word on the same event replaces the older
}

func pushMessage(look db.Appearance, f db.Subscriber, n *news) ([]byte, error) {
	w := spoken(f.Language)
	body := []rune(n.text)
	if len(body) > 300 { // the push services take about 4 KB
		body = append(body[:300], '…')
	}
	m := notification{Title: w.headings[n.event] + " · " + n.told.Title, Body: string(body), Tag: fmt.Sprintf("%s-%d", f.Kind, f.Event)}
	if v := look.Images["logo"]; v != "" {
		m.Icon = "/api/brand/logo?v=" + v
	}
	return json.Marshal(m)
}
