package notify

import (
	"context"
	"errors"
	"log"
	"sync"
	"time"

	"github.com/Vide0Master/viy/internal/aggregator/db"
	"github.com/Vide0Master/viy/internal/aggregator/monitor"
)

const (
	spacing  = time.Second // between two messages
	maxPause = 5 * time.Minute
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
	return &Notifier{o: o, t: t, noData: map[int64]time.Time{}}, nil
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
	n.notBefore, n.failures, n.lastError = time.Time{}, 0, ""
	n.code, n.pollError, n.nextPoll = "", "", time.Time{}
	clear(n.noData)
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

// Step is one round: it sends at most one message.
func (n *Notifier) Step(ctx context.Context) {
	n.poll(ctx)
	n.mu.Lock()
	t, gen := n.t, n.gen
	n.mu.Unlock()
	if t.ChatID == 0 {
		return
	}
	snapshot := n.o.Snapshot()
	service, message := n.compare(ctx, gen, snapshot, t.Language)
	if service == 0 {
		return
	}
	err := n.client(t).sendMessage(ctx, t.ChatID, t.ThreadID, message.text)
	if ctx.Err() != nil && err != nil {
		return // shutting down
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if gen != n.gen {
		return
	}
	if err == nil {
		// Remembered only now, so a message that never left is tried again.
		err = n.o.DB.SetNotified(context.WithoutCancel(ctx), service, message.status)
	}
	if err != nil {
		n.failed(ctx, err)
		return
	}
	n.succeeded()
}

type outgoing struct {
	status int64
	text   string
}

// compare remembers the silent changes and picks the message to send now; service 0 is none.
func (n *Notifier) compare(ctx context.Context, gen int, s monitor.Snapshot, language string) (service int64, out outgoing) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if gen != n.gen {
		return 0, out
	}
	sent, err := n.o.DB.Notified(ctx)
	if err != nil {
		n.failed(ctx, err)
		return 0, out
	}
	now := n.o.Now()
	// Also during a pause: "no data" is counted from when it began.
	quiet, due := next(s, sent, n.noData, now)
	for id, status := range quiet {
		if err := n.o.DB.SetNotified(ctx, id, status); err != nil {
			n.failed(ctx, err)
			return 0, out
		}
	}
	if due == nil || now.Before(n.notBefore) {
		return 0, out
	}
	return due.ID, outgoing{due.Status, text(s, *due, language)}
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
