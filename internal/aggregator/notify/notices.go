package notify

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"log"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Vide0Master/viy/internal/aggregator/db"
)

const (
	pinTries = 20
)

type words struct{ incident, maintenance, resolved, finished, services, expected string }

var noticeWords = map[string]words{
	"en": {"Incident", "Maintenance", "Incident resolved", "Maintenance finished", "Services", "Expected to end"},
	"uk": {"Інцидент", "Обслуговування", "Інцидент вирішено", "Обслуговування завершено", "Сервіси", "Очікуємо завершення"},
	"ru": {"Инцидент", "Обслуживание", "Инцидент решён", "Обслуживание завершено", "Сервисы", "Ожидаем завершение"},
}

var stageNames = map[string]map[string]string{
	"en": {"reported": "Reported", "investigating": "Investigating", "identified": "Cause found", "monitoring": "Monitoring", "resolved": "Resolved"},
	"uk": {"reported": "Повідомлено", "investigating": "Розслідуємо", "identified": "Причину знайдено", "monitoring": "Спостерігаємо", "resolved": "Вирішено"},
	"ru": {"reported": "Сообщено", "investigating": "Расследуем", "identified": "Причина найдена", "monitoring": "Наблюдаем", "resolved": "Решён"},
}

// notice is one thing to do for the chat: send, rewrite, or end a message.
type notice struct {
	kind   string
	id     int64
	stored *db.NoticeMessage // nil when nothing was sent yet
	text   string            // what the message is to say
	ended  string            // sent as a new message once it is over; "" says nothing
	over   bool
}

// clock is a time Telegram shows in the zone and the clock of whoever reads it; UTC is for old clients.
func clock(at int64) string {
	return fmt.Sprintf(`<tg-time unix="%d" format="dt">%s</tg-time>`, at, time.Unix(at, 0).UTC().Format("2006-01-02 15:04 UTC"))
}

// esc keeps what the administrator wrote from being taken for tags.
func esc(s string) string { return html.EscapeString(s) }

// short cuts a piece so that the whole stays under Telegram's limit; whole texts are never cut, tags would break.
func short(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return esc(s)
	}
	return esc(string([]rune(s)[:max])) + "…"
}

func hash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:8])
}

// notices does at most one thing a round: send, rewrite or end one message.
func (n *Notifier) notices(ctx context.Context, t db.Telegram, gen int) {
	n.cleanPins(ctx, t, gen)
	n.mu.Lock()
	wait := n.o.Now().Before(n.notBefore) || gen != n.gen
	n.mu.Unlock()
	if wait {
		return
	}
	todo, err := n.pending(ctx, t)
	if err != nil {
		n.mu.Lock()
		n.failed(ctx, err)
		n.mu.Unlock()
		return
	}
	if todo == nil {
		return
	}
	c := n.client(t)
	var failure error
	var message int64
	switch {
	case todo.stored == nil:
		message, failure = c.sendHTML(ctx, t.ChatID, t.ThreadID, todo.text, 0)
		if failure == nil {
			if err := c.pinMessage(ctx, t.ChatID, message); err != nil {
				log.Printf("notifications: %v", err) // without the right to pin the message still stands
			}
		}
	case todo.over:
		if todo.text != "" {
			// The message itself says it is over; a second edit of the same text is refused, which does not matter.
			if err := c.editHTML(ctx, t.ChatID, todo.stored.Message, todo.text); err != nil {
				log.Printf("notifications: %v", err)
			}
		}
		if todo.ended != "" {
			_, failure = c.sendHTML(ctx, t.ChatID, t.ThreadID, todo.ended, todo.stored.Message)
		}
		if failure == nil {
			if err := c.unpinMessage(ctx, t.ChatID, todo.stored.Message); err != nil {
				log.Printf("notifications: %v", err)
			}
		}
	default:
		failure = c.editHTML(ctx, t.ChatID, todo.stored.Message, todo.text)
		var refused *APIError
		if errors.As(failure, &refused) && refused.Code == 400 {
			log.Printf("notifications: %v", failure) // the message is gone; the next change will not be tried again either
			failure = nil
		}
	}
	if ctx.Err() != nil && failure != nil {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if gen != n.gen {
		return
	}
	if failure != nil {
		n.failed(ctx, failure)
		return
	}
	ctx = context.WithoutCancel(ctx)
	switch {
	case todo.over:
		err = n.o.DB.ForgetNoticeMessage(ctx, todo.kind, todo.id)
	case todo.stored == nil:
		n.pins[message] = 0
		err = n.o.DB.SaveNoticeMessage(ctx, db.NoticeMessage{Kind: todo.kind, ID: todo.id, Chat: t.ChatID, Message: message, Hash: hash(todo.text)})
	default:
		m := *todo.stored
		m.Hash = hash(todo.text)
		err = n.o.DB.SaveNoticeMessage(ctx, m)
	}
	if err != nil {
		n.failed(ctx, err)
		return
	}
	n.succeeded()
}

// pending finds the first message to send, rewrite or end; nil when the chat is up to date.
func (n *Notifier) pending(ctx context.Context, t db.Telegram) (*notice, error) {
	incidents, err := n.o.DB.Incidents(ctx)
	if err != nil {
		return nil, err
	}
	maintenances, err := n.o.DB.Maintenances(ctx)
	if err != nil {
		return nil, err
	}
	stored, err := n.o.DB.NoticeMessages(ctx)
	if err != nil {
		return nil, err
	}
	snapshot, now, w := n.o.Snapshot(), n.o.Now().Unix(), noticeWords[t.Language]
	names := func(list []db.Affected) string {
		var out []string
		for _, a := range list {
			for _, s := range snapshot.Services {
				if s.ID == a.ID {
					out = append(out, serviceTitle(snapshot, s.Service, t.Language))
				}
			}
		}
		return strings.Join(out, ", ")
	}
	var todo []notice
	for _, i := range incidents {
		item := notice{kind: "incident", id: i.ID, text: incidentText(i, names(i.Services), t.Language), over: i.Resolved(),
			ended: "✅ " + w.resolved + ": " + esc(i.Title)}
		if !item.over || slices.ContainsFunc(stored, func(m db.NoticeMessage) bool { return m.Kind == "incident" && m.ID == i.ID }) {
			todo = append(todo, item)
		}
	}
	for _, m := range maintenances {
		over := m.Finished || m.End != 0 && m.End <= now
		item := notice{kind: "maintenance", id: m.ID, text: maintenanceText(m, names(m.Services), now, over, t.Language), over: over,
			ended: "✅ " + w.finished + ": " + esc(m.Title)}
		early := m.Notice > 0 && now < m.Start-m.Notice
		if over && slices.ContainsFunc(stored, func(s db.NoticeMessage) bool { return s.Kind == "maintenance" && s.ID == m.ID }) || !over && !early {
			todo = append(todo, item)
		}
	}
	for _, m := range stored {
		i := slices.IndexFunc(todo, func(x notice) bool { return x.kind == m.Kind && x.id == m.ID })
		if m.Chat != t.ChatID {
			// The chat was changed: the old messages are not ours to touch there.
			if err := n.o.DB.ForgetNoticeMessage(ctx, m.Kind, m.ID); err != nil {
				return nil, err
			}
			if i >= 0 {
				todo[i].stored = nil
			}
			continue
		}
		if i < 0 { // deleted: nothing to say, only to unpin
			todo = append(todo, notice{kind: m.Kind, id: m.ID, stored: &m, over: true})
			continue
		}
		stored := m
		todo[i].stored = &stored
	}
	for _, x := range todo {
		if x.stored == nil || x.over || x.stored.Hash != hash(x.text) {
			return &x, nil
		}
	}
	return nil, nil
}

func incidentText(i db.Incident, services, language string) string {
	w := noticeWords[language]
	head := "⚠️ " + w.incident
	if i.Resolved() {
		head = "✅ " + w.resolved
	}
	lines := []string{head + ": " + esc(i.Title)}
	if services != "" {
		lines = append(lines, w.services+": "+esc(services))
	}
	lines = append(lines, "")
	for _, u := range i.Updates[:min(len(i.Updates), 10)] {
		line := fmt.Sprintf("• %s (%s)", stageNames[language][u.Stage], clock(u.At))
		if u.Text != "" {
			line += " — " + short(u.Text, 250)
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func maintenanceText(m db.Maintenance, services string, now int64, over bool, language string) string {
	w := noticeWords[language]
	head := "🛠 " + w.maintenance
	if over {
		head = "✅ " + w.finished
	}
	lines := []string{head + ": " + esc(m.Title), short(m.Description, 1000), clock(m.Start)}
	if d, ok := m.Next(now); ok && !over {
		lines[2] += " → " + w.expected + " " + clock(d.At)
		if d.Message != "" {
			lines = append(lines, short(d.Message, 250))
		}
	}
	if services != "" {
		lines = append(lines, w.services+": "+esc(services))
	}
	return strings.Join(lines, "\n")
}

// cleanPins deletes the notes Telegram wrote about the messages just pinned.
func (n *Notifier) cleanPins(ctx context.Context, t db.Telegram, gen int) {
	n.mu.Lock()
	offset, due := n.offset, len(n.pins) > 0 && gen == n.gen && !n.waiting()
	n.mu.Unlock()
	if !due {
		return
	}
	updates, err := n.client(t).getUpdates(ctx, offset)
	if err != nil {
		return // the pins are tried again; the notes may stay
	}
	var notes []int64
	n.mu.Lock()
	if gen != n.gen {
		n.mu.Unlock()
		return
	}
	for _, u := range updates {
		n.offset = max(n.offset, u.ID+1)
		m := u.Message
		if m == nil {
			m = u.ChannelPost
		}
		if m != nil && m.PinnedMessage != nil && m.Chat.ID == t.ChatID {
			if _, ours := n.pins[m.PinnedMessage.ID]; ours {
				delete(n.pins, m.PinnedMessage.ID)
				notes = append(notes, m.ID)
			}
		}
	}
	for id, tries := range n.pins {
		if tries+1 >= pinTries {
			delete(n.pins, id)
		} else {
			n.pins[id] = tries + 1
		}
	}
	n.mu.Unlock()
	for _, id := range notes {
		if err := n.client(t).deleteMessage(ctx, t.ChatID, id); err != nil {
			log.Printf("notifications: %v", err)
		}
	}
}
