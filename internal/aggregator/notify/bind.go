package notify

import (
	"cmp"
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

var adminConfirmations = map[string]string{
	"en": "✅ Viy will tell you here when something is wrong.",
	"uk": "✅ Вій писатиме вам сюди, коли щось не гаразд.",
	"ru": "✅ Вий будет писать вам сюда, когда что-то не так.",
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
	Admin       string     `json:"admin"` // the administrator's own chat, "" is not bound
	ForAdmin    bool       `json:"forAdmin,omitempty"`
	Code        string     `json:"code,omitempty"`
	CodeExpires *time.Time `json:"codeExpires,omitempty"`
	LastError   string     `json:"lastError,omitempty"` // "conflict", or what went wrong
	Access      string     `json:"access,omitempty"`    // what the bot could do in the chat just bound: "ok", or "noDelete" when it may not remove messages
}

func (n *Notifier) View() View {
	n.mu.Lock()
	defer n.mu.Unlock()
	v := View{HasToken: n.t.Token != "", Bot: n.t.Bot, Language: n.t.Language, LastError: cmp.Or(n.lastError, n.adminError), Access: n.access}
	if n.t.AdminID != 0 {
		v.Admin = n.t.Admin
	}
	if n.t.ChatID != 0 {
		v.Chat = n.t.Chat
	}
	if n.waiting() {
		expires := n.codeExpires
		v.Code, v.CodeExpires, v.ForAdmin = n.code, &expires, n.forAdmin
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
	t := n.t
	t.ChatID, t.ThreadID, t.Chat = 0, 0, ""
	return n.bindLocked(ctx, t, nil)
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
func (n *Notifier) StartBinding() error { return n.startBinding(false) }

// StartAdminBinding makes a code that is taken only in a private chat with the bot.
func (n *Notifier) StartAdminBinding() error { return n.startBinding(true) }

func (n *Notifier) startBinding(forAdmin bool) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.t.Token == "" {
		return ErrNoToken
	}
	n.code, n.codeExpires = rand.Text()[:8], n.o.Now().Add(codeLife)
	n.nextPoll, n.pollError, n.forAdmin = time.Time{}, "", forAdmin
	return nil
}

func (n *Notifier) UnbindAdmin(ctx context.Context) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.saveAdminLocked(ctx, 0, "")
}

// saveAdminLocked leaves alone what the status chat is taken to know.
func (n *Notifier) saveAdminLocked(ctx context.Context, chat int64, name string) error {
	t := n.t
	t.AdminID, t.Admin = chat, name
	if err := n.o.DB.SaveTelegram(ctx, t); err != nil {
		return err
	}
	n.t, n.adminError = t, ""
	return nil
}

// SendAdmin writes to the administrator's chat in the language it speaks.
func (n *Notifier) SendAdmin(ctx context.Context, text func(language string) string) error {
	n.mu.Lock()
	t := n.t
	n.mu.Unlock()
	if t.AdminID == 0 {
		return ErrNoChat
	}
	_, err := n.client(t).sendMessage(ctx, t.AdminID, 0, text(t.Language))
	n.mu.Lock()
	defer n.mu.Unlock()
	if err != nil {
		n.adminError = err.Error()
		return ErrTelegram
	}
	n.adminError = ""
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

// TestAdmin sends a test message to the administrator's chat.
func (n *Notifier) TestAdmin(ctx context.Context) error {
	return n.SendAdmin(ctx, func(language string) string { return testMessages[language] })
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
	t, gen, code, offset, forAdmin := n.t, n.gen, n.code, n.offset, n.forAdmin
	due := n.waiting() && !n.o.Now().Before(n.nextPoll)
	n.mu.Unlock()
	if !due {
		return
	}
	updates, err := n.client(t).getUpdates(ctx, offset)
	snapshot := n.o.Snapshot()

	n.mu.Lock()
	// Anything may have changed while Telegram was answering.
	if gen != n.gen || code != n.code || forAdmin != n.forAdmin {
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
		if m != nil && isBind(m.Text, t.Bot, code) && (!forAdmin || m.Chat.Type == "private") {
			found = m
			break
		}
	}
	if found == nil {
		n.mu.Unlock()
		return
	}
	if forAdmin {
		err = n.saveAdminLocked(context.WithoutCancel(ctx), found.Chat.ID, title(found))
		if err == nil {
			n.code = ""
		} else {
			n.adminError = err.Error()
		}
		language := n.t.Language
		n.mu.Unlock()
		if err == nil {
			_ = n.SendAdmin(ctx, func(string) string { return adminConfirmations[language] }) // a failure is shown on the page
		}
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
		n.verify(ctx, t, gen, found.ID)
	}
}

// verify takes the "/bind" message away, then sends a note and takes that away too. If the command could be
// removed the bot may keep the chat tidy; if the note could not be sent, the page shows why.
func (n *Notifier) verify(ctx context.Context, t db.Telegram, gen int, command int64) {
	c := n.client(t)
	tidy := c.deleteMessage(ctx, t.ChatID, command) == nil
	note, err := c.sendMessage(ctx, t.ChatID, t.ThreadID, confirmations[t.Language])
	if err == nil {
		// A bot may always take back its own message, so this proves nothing; it only leaves the chat clean.
		_ = c.deleteMessage(ctx, t.ChatID, note)
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	switch {
	case gen != n.gen:
	case err != nil:
		n.failed(ctx, err)
	default:
		n.succeeded()
		n.access = "noDelete"
		if tidy {
			n.access = "ok"
		}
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
