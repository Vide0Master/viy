package notify

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Vide0Master/viy/internal/aggregator/notify/telegramtest"
)

func fakeClient(t *testing.T) (*telegramtest.Fake, client) {
	f := telegramtest.New(t)
	return f, client{f.URL(), telegramtest.Token}
}

func TestSendMessage(t *testing.T) {
	f, c := fakeClient(t)
	if id, err := c.sendMessage(context.Background(), -100, 7, "hi <b>"); err != nil || id != 1 {
		t.Fatal(err)
	}
	if got := f.Sent(); len(got) != 1 || got[0] != (telegramtest.Sent{Chat: -100, Thread: 7, ID: 1, Text: "hi <b>"}) {
		t.Fatalf("%+v", got)
	}
}

func TestAPIError(t *testing.T) {
	f, c := fakeClient(t)
	f.Fail("sendMessage", `{"ok":false,"error_code":429,"description":"Too Many Requests","parameters":{"retry_after":7}}`)
	var e *APIError
	if _, err := c.sendMessage(context.Background(), 1, 0, "x"); !errors.As(err, &e) || e.Code != 429 || e.RetryAfter != 7*time.Second {
		t.Fatalf("%v", err)
	}
	f.Fail("sendMessage", `{"ok":false,"error_code":400,"description":"upgraded","parameters":{"migrate_to_chat_id":-1007}}`)
	if _, err := c.sendMessage(context.Background(), 1, 0, "x"); !errors.As(err, &e) || e.MigrateTo != -1007 {
		t.Fatalf("%v", err)
	}
}

func TestGetMeAndUpdates(t *testing.T) {
	f, c := fakeClient(t)
	if name, err := c.getMe(context.Background()); err != nil || name != "viy_test_bot" {
		t.Fatal(name, err)
	}
	f.Push(`{"message":{"text":"a","chat":{"id":5,"title":"T"},"message_thread_id":3,"is_topic_message":true}}`)
	f.Push(`{"channel_post":{"text":"b","chat":{"id":6,"username":"u","first_name":"F"}}}`)
	got, err := c.getUpdates(context.Background(), 0)
	if err != nil || len(got) != 2 || got[0].Message.Chat.Title != "T" || got[0].Message.ThreadID != 3 || !got[0].Message.IsTopic ||
		got[1].ChannelPost.Chat.FirstName != "F" || got[1].ChannelPost.Chat.Username != "u" {
		t.Fatalf("%+v %v", got, err)
	}
	if rest, _ := c.getUpdates(context.Background(), got[0].ID+1); len(rest) != 1 {
		t.Fatalf("%+v", rest)
	}
}

// The token is part of every request address, so no error may repeat it.
func TestErrorsHideToken(t *testing.T) {
	html := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<html>" + r.URL.Path))
	}))
	defer html.Close()
	echo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":false,"error_code":404,"description":"no ` + r.URL.Path + `"}`))
	}))
	defer echo.Close()
	secret := strings.Split(telegramtest.Token, ":")[1]
	for _, base := range []string{"http://127.0.0.1:1", html.URL, echo.URL} {
		_, err := client{base, telegramtest.Token}.getMe(context.Background())
		if err == nil || strings.Contains(err.Error(), secret) {
			t.Fatal(base, err)
		}
	}
}
