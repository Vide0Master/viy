package notify

import (
	"context"
	"crypto/rand"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/Vide0Master/viy/internal/aggregator/db"
)

var (
	ErrBadToken = errors.New("Telegram does not accept this token")
	ErrNoToken  = errors.New("no bot token")
	ErrNoChat   = errors.New("no chat is bound")
	ErrTelegram = errors.New("Telegram request failed") // details are in View.LastError
)

const (
	codeLife  = 10 * time.Minute
	pollEvery = 2 * time.Second
	pollRetry = 5 * time.Second
)

// Checked before any request: the token becomes part of its address.
var tokenRe = regexp.MustCompile(`^[0-9]{1,20}:[A-Za-z0-9_-]{10,100}$`)

var confirmations = map[string]string{
	"en": "✅ Viy will report status changes here.",
	"uk": "✅ Вій повідомлятиме тут про зміни статусів.",
	"ru": "✅ Вий будет сообщать здесь об изменениях статусов.",
}

var testMessages = map[string]string{
	"en": "Test message from Viy.",
	"uk": "Перевірочне повідомлення від Вія.",
	"ru": "Проверочное сообщение от Вия.",
}

// View is what the admin sees; the token itself never leaves.
type View struct {
	HasToken    bool       `json:"hasToken"`
	Bot         string     `json:"bot"`
	Chat        string     `json:"chat"` // "" is not bound
	Language    string     `json:"language"`
	Code        string     `json:"code,omitempty"`
	CodeExpires *time.Time `json:"codeExpires,omitempty"`
	LastError   string     `json:"lastError,omitempty"` // "conflict", or what went wrong
}

func (n *Notifier) View() View {
	n.mu.Lock()
	defer n.mu.Unlock()
	v := View{HasToken: n.t.Token != "", Bot: n.t.Bot, Language: n.t.Language, LastError: n.lastError}
	if n.t.ChatID != 0 {
		v.Chat = n.t.Chat
	}
	if n.waiting() {
		expires := n.codeExpires
		v.Code, v.CodeExpires = n.code, &expires
		if n.pollError != "" {
			v.LastError = n.pollError
		}
	}
	return v
}

// waiting says whether a code is still good; mu is held.
func (n *Notifier) waiting() bool { return n.code != "" && n.o.Now().Before(n.codeExpires) }

// SetToken saves a token Telegram accepts. The chat has to be bound again.
func (n *Notifier) SetToken(ctx context.Context, token string) error {
	token = strings.TrimSpace(token)
	if !tokenRe.MatchString(token) {
		return ErrBadToken
	}
	bot, err := n.client(db.Telegram{Token: token}).getMe(ctx)
	var refused *APIError
	if errors.As(err, &refused) && (refused.Code == 401 || refused.Code == 404) {
		return ErrBadToken
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if err != nil {
		n.lastError = err.Error()
		return ErrTelegram
	}
	n.offset = 0
	return n.bindLocked(ctx, db.Telegram{Token: token, Bot: bot, Language: n.t.Language}, nil)
}

func (n *Notifier) DeleteToken(ctx context.Context) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.offset = 0
	return n.bindLocked(ctx, db.Telegram{Language: n.t.Language}, nil)
}

func (n *Notifier) Unbind(ctx context.Context) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.bindLocked(ctx, db.Telegram{Token: n.t.Token, Bot: n.t.Bot, Language: n.t.Language}, nil)
}

func (n *Notifier) SetLanguage(ctx context.Context, language string) error {
	if _, ok := builtinNames[language]; !ok {
		return db.Invalid{Field: "language"}
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	t := n.t
	t.Language = language
	if err := n.o.DB.SaveTelegram(ctx, t); err != nil {
		return err
	}
	n.t = t
	return nil
}

// StartBinding makes a new code to be sent to the bot as "/bind CODE".
func (n *Notifier) StartBinding() error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.t.Token == "" {
		return ErrNoToken
	}
	n.code, n.codeExpires = rand.Text()[:8], n.o.Now().Add(codeLife)
	n.nextPoll, n.pollError = time.Time{}, ""
	return nil
}

// Test sends a message now, whatever pause is running.
func (n *Notifier) Test(ctx context.Context) error {
	n.mu.Lock()
	t, gen := n.t, n.gen
	n.mu.Unlock()
	if t.ChatID == 0 {
		return ErrNoChat
	}
	return n.send(ctx, t, gen, testMessages[t.Language])
}

// send delivers a message that is not a status change.
func (n *Notifier) send(ctx context.Context, t db.Telegram, gen int, text string) error {
	_, err := n.client(t).sendMessage(ctx, t.ChatID, t.ThreadID, text)
	n.mu.Lock()
	defer n.mu.Unlock()
	switch {
	case gen != n.gen:
	case err == nil:
		n.succeeded()
	default:
		n.failed(ctx, err)
	}
	if err != nil {
		return ErrTelegram
	}
	return nil
}

// poll reads messages to the bot while a code waits, and binds the chat that sends it.
func (n *Notifier) poll(ctx context.Context) {
	n.mu.Lock()
	t, gen, code, offset := n.t, n.gen, n.code, n.offset
	due := n.waiting() && !n.o.Now().Before(n.nextPoll)
	n.mu.Unlock()
	if !due {
		return
	}
	updates, err := n.client(t).getUpdates(ctx, offset)
	snapshot := n.o.Snapshot()

	n.mu.Lock()
	// Anything may have changed while Telegram was answering.
	if gen != n.gen || code != n.code {
		n.mu.Unlock()
		return
	}
	n.nextPoll = n.o.Now().Add(pollEvery)
	if err != nil {
		var refused *APIError
		if errors.As(err, &refused) && refused.Code == 409 {
			n.pollError = "conflict"
		} else {
			n.pollError = err.Error()
		}
		n.nextPoll = n.o.Now().Add(pollRetry)
		n.mu.Unlock()
		return
	}
	n.pollError = ""
	var found *message
	for _, u := range updates {
		n.offset = u.ID + 1
		m := u.Message
		if m == nil {
			m = u.ChannelPost
		}
		if m != nil && isBind(m.Text, t.Bot, code) {
			found = m
			break
		}
	}
	if found == nil {
		n.mu.Unlock()
		return
	}
	t = n.t
	t.ChatID, t.ThreadID, t.Chat = found.Chat.ID, 0, title(found)
	if found.IsTopic {
		t.ThreadID = found.ThreadID
	}
	err = n.bindLocked(context.WithoutCancel(ctx), t, seed(snapshot))
	if err != nil {
		n.lastError = err.Error()
	}
	gen = n.gen
	n.mu.Unlock()
	if err == nil {
		_ = n.send(ctx, t, gen, confirmations[t.Language]) // a failure is shown on the page
	}
}

func isBind(text, bot, code string) bool {
	words := strings.Fields(text)
	return len(words) == 2 && (words[0] == "/bind" || strings.EqualFold(words[0], "/bind@"+bot)) && strings.EqualFold(words[1], code)
}

func title(m *message) string {
	switch {
	case m.Chat.Title != "":
		return m.Chat.Title
	case m.Chat.Username != "":
		return "@" + m.Chat.Username
	}
	return m.Chat.FirstName
}
