// Package telegramtest is a stand-in for the Telegram Bot API.
package telegramtest

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
)

const Token = "123456:TEST-token_for_fake"

type Sent struct {
	Chat, Thread, ID int64
	Text             string
	Reply            int64 // the message this one answers
}

type hold struct{ entered, released chan struct{} }

type Fake struct {
	srv *httptest.Server

	mu       sync.Mutex
	sent     []Sent
	edited   []Sent
	deleted  []Sent
	pinned   []int64
	unpinned []int64
	updates  []map[string]any
	fail     map[string][]string
	holds    map[string]hold
	calls    map[string]int
}

func New(t testing.TB) *Fake {
	f := &Fake{fail: map[string][]string{}, holds: map[string]hold{}, calls: map[string]int{}}
	f.srv = httptest.NewServer(f)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *Fake) URL() string { return f.srv.URL }

// Close makes Telegram unreachable.
func (f *Fake) Close() { f.srv.Close() }

func (f *Fake) Sent() []Sent {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.sent)
}

// Edited lists the edits of sent messages, oldest first.
func (f *Fake) Edited() []Sent {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.edited)
}

// Deleted lists the messages taken away, oldest first.
func (f *Fake) Deleted() []Sent {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.deleted)
}

// Pinned lists the messages pinned, oldest first; every pin also queues the service message Telegram writes about it.
func (f *Fake) Pinned() []int64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.pinned)
}

func (f *Fake) Unpinned() []int64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.unpinned)
}

// Push queues one update, given as its JSON without update_id.
func (f *Fake) Push(update string) {
	var u map[string]any
	if err := json.Unmarshal([]byte(update), &u); err != nil {
		panic(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	u["update_id"] = len(f.updates) + 1
	f.updates = append(f.updates, u)
}

// Fail makes the next call of method answer with body.
func (f *Fake) Fail(method, body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fail[method] = append(f.fail[method], body)
}

// Hold makes the next call of method wait for release.
func (f *Fake) Hold(method string) (entered <-chan struct{}, release func()) {
	h := hold{make(chan struct{}), make(chan struct{})}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.holds[method] = h
	return h.entered, sync.OnceFunc(func() { close(h.released) })
}

func (f *Fake) Calls(method string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[method]
}

func (f *Fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	token, method, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/bot"), "/")
	var in struct {
		ChatID    int64  `json:"chat_id"`
		MessageID int64  `json:"message_id"`
		ThreadID  int64  `json:"message_thread_id"`
		Text      string `json:"text"`
		Offset    int    `json:"offset"`
		Reply     struct {
			ID int64 `json:"message_id"`
		} `json:"reply_parameters"`
	}
	data, _ := io.ReadAll(r.Body)
	_ = json.Unmarshal(data, &in)
	f.mu.Lock()
	f.calls[method]++
	h, held := f.holds[method]
	delete(f.holds, method)
	f.mu.Unlock()
	if held {
		close(h.entered)
		select {
		case <-h.released:
		case <-r.Context().Done():
			return
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if queued := f.fail[method]; len(queued) > 0 {
		f.fail[method] = queued[1:]
		_, _ = io.WriteString(w, queued[0])
		return
	}
	var result any = true
	switch {
	case token != Token:
		_, _ = io.WriteString(w, `{"ok":false,"error_code":401,"description":"Unauthorized"}`)
		return
	case method == "getMe":
		result = map[string]any{"username": "viy_test_bot"}
	case method == "getUpdates":
		result = f.updates[min(max(in.Offset-1, 0), len(f.updates)):]
		if len(f.updates) == 0 {
			result = []any{}
		}
	case method == "sendMessage":
		id := int64(len(f.sent) + 1)
		f.sent = append(f.sent, Sent{in.ChatID, in.ThreadID, id, in.Text, in.Reply.ID})
		result = map[string]any{"message_id": id}
	case method == "deleteMessage":
		f.deleted = append(f.deleted, Sent{in.ChatID, 0, in.MessageID, "", 0})
	case method == "pinChatMessage":
		f.pinned = append(f.pinned, in.MessageID)
		f.updates = append(f.updates, map[string]any{"update_id": len(f.updates) + 1, "message": map[string]any{
			"message_id": 1000 + len(f.pinned), "chat": map[string]any{"id": in.ChatID, "type": "supergroup"},
			"pinned_message": map[string]any{"message_id": in.MessageID}}})
	case method == "unpinChatMessage":
		f.unpinned = append(f.unpinned, in.MessageID)
	case method == "editMessageText":
		f.edited = append(f.edited, Sent{in.ChatID, 0, in.MessageID, in.Text, 0})
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": result})
}
