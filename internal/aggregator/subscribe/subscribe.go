// Package subscribe writes to those who follow an incident or a maintenance,
// by mail or through their browser.
//
// There is no queue of letters: each follower keeps what they have been told,
// and every pass sends the next thing that differs from it.
package subscribe

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log"
	"slices"
	"time"

	"github.com/Vide0Master/viy/internal/aggregator/db"
	"github.com/Vide0Master/viy/internal/aggregator/mailer"
)

const (
	pause    = 15 * time.Second
	maxTries = 5
)

type Options struct {
	DB  *db.DB
	Now func() time.Time
	// Send is the outside world; nil is the real one.
	Send func(ctx context.Context, m db.Mail, l mailer.Letter) error
	Push func(ctx context.Context, keys db.Push, to Device, message []byte) error
	// Mailed and Pushed hear how each sending went; either may be nil.
	Mailed, Pushed func(error)
}

type Service struct{ o Options }

func New(o Options) *Service {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Send == nil {
		o.Send = mailer.SendLetter
	}
	if o.Push == nil {
		o.Push = sendPush(outside)
	}
	for _, hear := range []*func(error){&o.Mailed, &o.Pushed} {
		if *hear == nil {
			*hear = func(error) {}
		}
	}
	return &Service{o}
}

func (s *Service) Run(ctx context.Context) {
	tick := time.NewTicker(pause)
	defer tick.Stop()
	for {
		if err := s.Step(ctx); err != nil && ctx.Err() == nil {
			log.Printf("subscriptions: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

type events struct {
	incidents   []db.Incident
	maintenance []db.Maintenance
}

func (s *Service) events(ctx context.Context) (e events, err error) {
	if e.incidents, err = s.o.DB.Incidents(ctx); err == nil {
		e.maintenance, err = s.o.DB.Maintenances(ctx)
	}
	return e, err
}

func (e events) incident(id int64) (db.Incident, bool) {
	i := slices.IndexFunc(e.incidents, func(x db.Incident) bool { return x.ID == id })
	if i < 0 {
		return db.Incident{}, false
	}
	return e.incidents[i], true
}

func (e events) window(id int64) (db.Maintenance, bool) {
	i := slices.IndexFunc(e.maintenance, func(x db.Maintenance) bool { return x.ID == id })
	if i < 0 {
		return db.Maintenance{}, false
	}
	return e.maintenance[i], true
}

// Name is what a maintenance is called; one planned before it had a title goes by its first words.
func Name(m db.Maintenance) string {
	if m.Title != "" {
		return m.Title
	}
	return firstWords(m.Description)
}

// state is what there is to know of a maintenance now.
func state(m db.Maintenance, now int64) db.Told {
	t := db.Told{Title: Name(m), Started: m.Start <= now, Start: m.Start}
	for _, d := range m.Deadlines {
		t.Deadlines = append(t.Deadlines, d.At)
	}
	if next, ok := m.Next(now); ok {
		t.Message = next.Message
	}
	return t
}

// open returns what a new follower is taken to know, or false when there is nothing to follow.
func open(e events, kind string, id, now int64) (db.Told, bool) {
	switch kind {
	case "incident":
		i, ok := e.incident(id)
		if !ok || len(i.Updates) == 0 || i.Resolved() {
			return db.Told{}, false
		}
		return db.Told{Update: i.Updates[0].ID, Title: i.Title}, true
	case "maintenance":
		m, ok := e.window(id)
		if !ok || m.Finished || m.End != 0 && m.End <= now || m.Notice > 0 && now < m.Start-m.Notice {
			return db.Told{}, false
		}
		return state(m, now), true
	}
	return db.Told{}, false
}

// news is the next letter owed to a follower.
type news struct {
	event string // a key of the letter's headings
	text  string
	at    int64
	told  db.Told
	last  bool // nothing will follow
	m     db.Maintenance
}

// next returns what to tell, if anything; gone says the follower is to be dropped without a word.
func next(e events, f db.Subscriber, now int64) (n *news, gone bool) {
	if f.Kind == "incident" {
		i, ok := e.incident(f.Event)
		if !ok {
			return nil, true
		}
		for _, u := range slices.Backward(i.Updates) { // oldest first
			if u.ID <= f.Told.Update {
				continue
			}
			if !f.Confirmed {
				return nil, i.Resolved()
			}
			told := db.Told{Update: u.ID, Title: i.Title}
			return &news{event: u.Stage, text: u.Text, at: u.At, told: told, last: u.Stage == "resolved"}, false
		}
		return nil, i.Resolved()
	}
	m, ok := e.window(f.Event)
	if !ok {
		if !f.Confirmed {
			return nil, true
		}
		return &news{event: "cancelled", at: now, told: f.Told, last: true}, false
	}
	over := m.Finished || m.End != 0 && m.End <= now
	if !f.Confirmed {
		return nil, over
	}
	told := state(m, now)
	n = &news{at: now, told: told, m: m, text: m.Description}
	switch {
	case over && m.Finished && m.End < m.Start:
		n.event, n.last = "cancelled", true
	case over:
		n.event, n.last = "finished", true
	case told.Started && !f.Told.Started:
		n.event = "started"
		n.text = joined(m.Description, told.Message)
	case told.Start != f.Told.Start || !slices.Equal(told.Deadlines, f.Told.Deadlines):
		n.event = "moved"
		n.text = joined(m.Description, told.Message)
	case told.Message != "" && told.Message != f.Told.Message:
		n.event, n.text = "message", told.Message
	default:
		return nil, false
	}
	return n, false
}

// Step writes at most one letter to each follower who is owed one.
func (s *Service) Step(ctx context.Context) error {
	settings, err := s.o.DB.Mail(ctx)
	if err != nil {
		return err
	}
	push, err := s.o.DB.Push(ctx)
	mail := settings.Server != "" && settings.Subscriptions
	if err != nil || !mail && !push.Enabled {
		return err
	}
	now := s.o.Now()
	followers, err := s.o.DB.Due(ctx, now)
	if err != nil || len(followers) == 0 {
		return err
	}
	e, err := s.events(ctx)
	if err != nil {
		return err
	}
	look, err := s.o.DB.Appearance(ctx)
	if err != nil {
		return err
	}
	for _, f := range followers {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if f.Push == "" && !mail || f.Push != "" && !push.Enabled {
			continue
		}
		n, gone := next(e, f, now.Unix())
		if gone {
			err = s.o.DB.Forget(ctx, f.ID)
		} else if n != nil {
			err = s.tell(ctx, settings, push, look, f, n)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) tell(ctx context.Context, m db.Mail, keys db.Push, look db.Appearance, f db.Subscriber, n *news) error {
	var send func() error
	if f.Push == "" {
		letter, err := newsLetter(m, look, f, n)
		if err != nil {
			return err
		}
		send = func() error {
			err := s.o.Send(ctx, m, letter)
			s.o.Mailed(err)
			return err
		}
	} else {
		to := Device{Endpoint: f.Email}
		if err := json.Unmarshal([]byte(f.Push), &to.Keys); err != nil {
			return err
		}
		// One stored before only push services were taken.
		if to.Check() != nil {
			return s.o.DB.Forget(ctx, f.ID)
		}
		message, err := pushMessage(look, f, n)
		if err != nil {
			return err
		}
		send = func() error {
			err := s.o.Push(ctx, keys, to, message)
			// A browser that is gone says nothing against the service.
			if !errors.Is(err, ErrGone) {
				s.o.Pushed(err)
			}
			return err
		}
	}
	if err := send(); errors.Is(err, ErrGone) {
		return s.o.DB.Forget(ctx, f.ID)
	} else if err != nil {
		// The address stays out of the log.
		log.Printf("subscriptions: news of %s %d did not leave: %v", f.Kind, f.Event, err)
		if f.Tries+1 < maxTries {
			return s.o.DB.Retry(ctx, f.ID, s.o.Now().Add(time.Minute<<f.Tries))
		}
	}
	if n.last {
		return s.o.DB.Forget(ctx, f.ID)
	}
	return s.o.DB.Heard(ctx, f.ID, n.told)
}

func newToken() (string, error) {
	secret := make([]byte, 24)
	_, err := rand.Read(secret)
	return base64.RawURLEncoding.EncodeToString(secret), err
}

// AskPush records a browser's wish to follow; the caller has checked the device.
func (s *Service) AskPush(ctx context.Context, kind string, id int64, language string, to Device) error {
	push, err := s.o.DB.Push(ctx)
	if err != nil {
		return err
	}
	e, err := s.events(ctx)
	if err != nil {
		return err
	}
	told, ok := open(e, kind, id, s.o.Now().Unix())
	if !ok || !push.Enabled {
		return db.ErrNotFound
	}
	keys, err := json.Marshal(to.Keys)
	if err != nil {
		return err
	}
	token, err := newToken()
	if err != nil {
		return err
	}
	return s.o.DB.SubscribePush(ctx, db.Subscriber{Kind: kind, Event: id, Email: to.Endpoint, Push: string(keys), Language: language, Told: told, Token: token}, s.o.Now().Unix())
}

// Ask records a wish to follow and sends the letter that confirms it. It is
// db.ErrNotFound when there is nothing to follow; the letter leaves after the
// answer, so neither tells whether the address was already here.
func (s *Service) Ask(ctx context.Context, kind string, id int64, email, language string) error {
	settings, err := s.o.DB.Mail(ctx)
	if err != nil {
		return err
	}
	e, err := s.events(ctx)
	if err != nil {
		return err
	}
	told, ok := open(e, kind, id, s.o.Now().Unix())
	if !ok || settings.Server == "" || !settings.Subscriptions {
		return db.ErrNotFound
	}
	token, err := newToken()
	if err != nil {
		return err
	}
	f := db.Subscriber{Kind: kind, Event: id, Email: email, Language: language, Told: told, Token: token}
	send, err := s.o.DB.Subscribe(ctx, &f, s.o.Now())
	if err != nil || !send {
		return err
	}
	look, err := s.o.DB.Appearance(ctx)
	if err != nil {
		return err
	}
	letter, err := confirmLetter(settings, look, f)
	if err != nil {
		return err
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		err := s.o.Send(ctx, settings, letter)
		s.o.Mailed(err)
		if err != nil {
			log.Printf("subscriptions: a letter to confirm did not leave: %v", err)
		}
	}()
	return nil
}
