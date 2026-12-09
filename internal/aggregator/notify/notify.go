package notify

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/Vide0Master/viy/internal/aggregator/db"
	"github.com/Vide0Master/viy/internal/aggregator/monitor"
	"github.com/Vide0Master/viy/internal/status"
)

const (
	spacing  = time.Second // between two messages
	maxPause = 5 * time.Minute
	maxLines = 30 // of one message; the rest follow in the next
)

type Options struct {
	DB       *db.DB
	Snapshot func() monitor.Snapshot
	Now      func() time.Time
	BaseURL  string // "" is Telegram itself
}

// Notifier holds mu while it writes to the database, never while it talks to Telegram.
type Notifier struct {
	o Options

	mu        sync.Mutex
	t         db.Telegram
	gen       int // grows when the token or chat changes; older answers are dropped
	notBefore time.Time
	failures  int
	lastError string
	noData    map[int64]time.Time

	// Binding: messages to the bot are read only while a code waits.
	code        string
	codeExpires time.Time
	offset      int64
	nextPoll    time.Time
	pollError   string
	forAdmin    bool // the waiting code binds the administrator's chat
	adminError  string
	pins        map[int64]int // messages just pinned, with the tries made to find Telegram's note about it
	access      string        // what the bot could do in the chat just bound: "ok" or "noDelete"
}

// New loads the stored settings.
func New(ctx context.Context, o Options) (*Notifier, error) {
	if o.BaseURL == "" {
		o.BaseURL = telegramURL
	}
	t, err := o.DB.Telegram(ctx)
	if err != nil {
		return nil, err
	}
	return &Notifier{o: o, t: t, noData: map[int64]time.Time{}, pins: map[int64]int{}}, nil
}

// Run reports changes until ctx ends.
func (n *Notifier) Run(ctx context.Context) {
	tick := time.NewTicker(spacing)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			n.Step(ctx)
		}
	}
}

func (n *Notifier) client(t db.Telegram) client { return client{n.o.BaseURL, t.Token} }

// replace puts new settings in force and forgets everything about the old ones; mu is held.
func (n *Notifier) replace(t db.Telegram) {
	n.t = t
	n.gen++
	n.notBefore, n.failures, n.lastError, n.adminError = time.Time{}, 0, "", ""
	n.code, n.pollError, n.nextPoll, n.access = "", "", time.Time{}, ""
	clear(n.noData)
	clear(n.pins)
}

// bind saves the settings together with what their chat is taken to know.
func (n *Notifier) bind(ctx context.Context, t db.Telegram, sent map[int64]int64) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.bindLocked(ctx, t, sent)
}

func (n *Notifier) bindLocked(ctx context.Context, t db.Telegram, sent map[int64]int64) error {
	if err := n.o.DB.BindTelegram(ctx, t, sent); err != nil {
		return err
	}
	n.replace(t)
	return nil
}

// Step is one round: it sends at most one message, with every change due.
func (n *Notifier) Step(ctx context.Context) {
	n.poll(ctx)
	n.mu.Lock()
	t, gen := n.t, n.gen
	n.mu.Unlock()
	if t.ChatID == 0 {
		return
	}
	lines := n.compare(ctx, gen, n.o.Snapshot(), t.Language)
	if len(lines) == 0 {
		n.notices(ctx, t, gen)
		return
	}
	texts := make([]string, len(lines))
	for i, l := range lines {
		texts[i] = l.text
	}
	message, err := n.client(t).sendMessage(ctx, t.ChatID, t.ThreadID, strings.Join(texts, "\n"))
	if ctx.Err() != nil && err != nil {
		return // shutting down
	}
	edits := n.remember(ctx, gen, t.Language, lines, message, err)
	for id, text := range edits {
		// shortcut: an edit that fails is not retried; the recovery itself has been told.
		if err := n.client(t).editMessage(ctx, t.ChatID, id, text); err != nil {
			log.Printf("notifications: %v", err)
		}
	}
}

type outgoing struct {
	service, status int64
	effect          status.Effect
	text            string
}

// compare remembers the silent changes and picks what to send now.
func (n *Notifier) compare(ctx context.Context, gen int, s monitor.Snapshot, language string) []outgoing {
	n.mu.Lock()
	defer n.mu.Unlock()
	if gen != n.gen {
		return nil
	}
	sent, err := n.o.DB.Notified(ctx)
	if err != nil {
		n.failed(ctx, err)
		return nil
	}
	now := n.o.Now()
	// Also during a pause: "no data" is counted from when it began.
	quiet, due := next(s, sent, n.noData, now)
	for id, status := range quiet {
		if err := n.o.DB.SetNotified(ctx, id, status); err != nil {
			n.failed(ctx, err)
			return nil
		}
	}
	if now.Before(n.notBefore) {
		return nil
	}
	var out []outgoing
	for _, service := range due[:min(len(due), maxLines)] {
		out = append(out, outgoing{service.ID, service.Full, definition(s.Defs, service.Full).Effect, text(s, service, language)})
	}
	return out
}

// remember records what the chat now knows and returns the earlier messages to rewrite.
func (n *Notifier) remember(ctx context.Context, gen int, language string, lines []outgoing, message int64, sendErr error) map[int64]string {
	n.mu.Lock()
	defer n.mu.Unlock()
	if gen != n.gen {
		return nil
	}
	if sendErr != nil {
		n.failed(ctx, sendErr)
		return nil
	}
	// Remembered only now, so a message that never left is tried again.
	ctx = context.WithoutCancel(ctx)
	now := n.o.Now()
	edits := map[int64]string{}
	var card []db.CardLine
	problem := false
	for i, l := range lines {
		if err := n.o.DB.SetNotified(ctx, l.service, l.status); err != nil {
			n.failed(ctx, err)
			return nil
		}
		open := l.effect == status.Degraded || l.effect == status.Outage
		problem = problem || open
		card = append(card, db.CardLine{Message: message, Position: i, Service: l.service, Line: l.text, Open: open, At: now.Unix()})
		if l.effect != status.OK {
			continue
		}
		changed, err := n.o.DB.CloseCards(ctx, l.service, func(at int64) string {
			return fmt.Sprintf(recoveredMarks[language], (now.Unix()-at)/60)
		})
		if err != nil {
			n.failed(ctx, err)
			return nil
		}
		for _, old := range changed {
			edits[old[0].Message] = rewrite(old)
		}
	}
	if problem {
		if err := n.o.DB.SaveCard(ctx, card); err != nil {
			n.failed(ctx, err)
			return nil
		}
	}
	n.succeeded()
	return edits
}

func rewrite(card []db.CardLine) string {
	lines := make([]string, len(card))
	for i, l := range card {
		lines[i] = l.Line + l.Mark
	}
	return strings.Join(lines, "\n")
}

// succeeded and failed set when the next message may go; mu is held.
func (n *Notifier) succeeded() {
	n.failures, n.lastError = 0, ""
	n.notBefore = n.o.Now().Add(spacing)
}

func (n *Notifier) failed(ctx context.Context, err error) {
	var refused *APIError
	isAPI := errors.As(err, &refused)
	n.lastError = err.Error()
	log.Printf("notifications: %v", err)
	now := n.o.Now()
	switch {
	case isAPI && refused.RetryAfter > 0:
		n.notBefore = now.Add(refused.RetryAfter)
	case isAPI && refused.MigrateTo != 0:
		n.t.ChatID = refused.MigrateTo
		if err := n.o.DB.SaveTelegram(context.WithoutCancel(ctx), n.t); err != nil {
			n.lastError = err.Error()
		}
		n.notBefore = now.Add(spacing)
	default:
		n.failures++
		pause := maxPause
		if n.failures < 10 {
			pause = min(spacing<<(n.failures-1), maxPause)
		}
		n.notBefore = now.Add(pause)
	}
}
