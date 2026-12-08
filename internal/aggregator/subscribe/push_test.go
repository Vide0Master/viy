package subscribe

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/Vide0Master/viy/internal/aggregator/db"
)

func device(endpoint string) Device {
	d := Device{Endpoint: endpoint}
	// A browser's keys: an uncompressed P-256 point and 16 random bytes.
	d.Keys.P256dh = "BNNL5ZaTfK81qhXOx23-wewhigUeFb632jN6LvRWCFH1ubQr77FE_9qV1FuojuRmHP42zmf34rXgW80OvUVDgTk"
	d.Keys.Auth = "zqbxT6JKstKSY9JKibZLSQ"
	return d
}

func TestOnlyBrowserLikeDevicesAreTaken(t *testing.T) {
	for _, good := range []string{"https://fcm.googleapis.com/fcm/send/a", "https://updates.push.services.mozilla.com/wpush/v2/a",
		"https://web.push.apple.com/a", "https://wns2-par02p.notify.windows.com/w/?token=a"} {
		must(t, device(good).Check())
	}
	// Anybody's own server, and names that only look like a service's.
	for _, bad := range []string{"https://push.example.com/a", "https://fcm.googleapis.com.example.com/a", "https://evilpush.apple.com/a",
		"http://fcm.googleapis.com/a", "https://fcm.googleapis.com:8443/a", "https://user@fcm.googleapis.com/a", "https:///a"} {
		if device(bad).Check() == nil {
			t.Error(bad)
		}
	}
	for _, a := range []string{"127.0.0.1", "10.0.0.1", "192.168.1.1", "169.254.169.254", "100.64.0.1", "::1", "fd00::1", "::ffff:127.0.0.1", "0.0.0.0"} {
		if public(netip.MustParseAddr(a)) {
			t.Error(a)
		}
	}
	if !public(netip.MustParseAddr("142.250.74.106")) {
		t.Error("a public address was refused")
	}
}

func TestTheSenderSignsEncryptsAndNoticesTheGone(t *testing.T) {
	keys, err := NewPushKeys()
	must(t, err)
	answer := http.StatusCreated
	var auth, encoding string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth, encoding = r.Header.Get("Authorization"), r.Header.Get("Content-Encoding")
		w.WriteHeader(answer)
	}))
	defer srv.Close()
	send := sendPush(srv.Client())
	must(t, send(ctx, keys, device(srv.URL), []byte(`{"title":"x"}`)))
	if !strings.HasPrefix(auth, "vapid ") || encoding != "aes128gcm" {
		t.Fatal(auth, encoding)
	}
	answer = http.StatusGone
	if err := send(ctx, keys, device(srv.URL), nil); err != ErrGone {
		t.Fatal(err)
	}
	// The real client does not reach this machine.
	if err := sendPush(outside)(ctx, keys, device(srv.URL), nil); err == nil || strings.Contains(err.Error(), srv.URL) {
		t.Fatal(err)
	}
}

func TestAFollowingBrowserHearsTheNews(t *testing.T) {
	w := setup(t)
	var pushed []string
	var failure error
	w.o.Push = func(_ context.Context, _ db.Push, _ Device, m []byte) error {
		pushed = append(pushed, string(m))
		return failure
	}
	must(t, w.d.SaveMail(ctx, db.Mail{Server: "smtp.example.com", Port: 587, Security: "starttls", From: "viy@example.com", PageURL: "https://status.example.com"}))
	i := db.Incident{Title: "Down"}
	must(t, w.d.CreateIncident(ctx, &i, db.Update{At: w.now.Unix(), Stage: "investigating", Text: "Looking"}))
	id := i.ID
	var err error
	to := device("https://fcm.googleapis.com/fcm/send/abc")
	if err := w.AskPush(ctx, "incident", id, "en", to); err != db.ErrNotFound {
		t.Fatal("switched off, yet taken", err)
	}
	must(t, w.d.SavePush(ctx, db.Push{Enabled: true, Public: "p", Private: "k"}))
	must(t, w.AskPush(ctx, "incident", id, "en", to))
	must(t, w.AskPush(ctx, "incident", id, "en", to))
	following, err := w.d.Following(ctx, to.Endpoint)
	must(t, err)
	if len(following) != 1 {
		t.Fatal(following)
	}
	must(t, w.d.AddUpdate(ctx, id, db.Update{At: w.now.Unix(), Stage: "monitoring", Text: "Fixed, watching"}))
	w.now = w.now.Add(time.Second)
	must(t, w.Step(ctx))
	if len(pushed) != 1 || !strings.Contains(pushed[0], "Fixed, watching") {
		t.Fatal(pushed)
	}
	failure = ErrGone
	must(t, w.d.AddUpdate(ctx, id, db.Update{At: w.now.Unix(), Stage: "identified", Text: "again"}))
	w.now = w.now.Add(time.Second)
	must(t, w.Step(ctx))
	if following, _ = w.d.Following(ctx, to.Endpoint); len(following) != 0 {
		t.Fatal("kept a gone browser", following)
	}
}
