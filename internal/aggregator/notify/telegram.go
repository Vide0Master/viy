// Package notify tells a Telegram chat about status changes.
package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	telegramURL = "https://api.telegram.org"
	maxAnswer   = 1 << 20
)

var httpClient = &http.Client{Timeout: 15 * time.Second}

// APIError is Telegram refusing a request.
type APIError struct {
	Code        int
	Description string
	RetryAfter  time.Duration
	MigrateTo   int64 // the new ID of a group that became a supergroup
}

func (e *APIError) Error() string { return fmt.Sprintf("Telegram: %d %s", e.Code, e.Description) }

type client struct{ base, token string }

type update struct {
	ID          int64    `json:"update_id"`
	Message     *message `json:"message"`
	ChannelPost *message `json:"channel_post"`
}

type message struct {
	ID   int64  `json:"message_id"`
	Text string `json:"text"`
	Chat struct {
		ID        int64  `json:"id"`
		Type      string `json:"type"`
		Title     string `json:"title"`
		Username  string `json:"username"`
		FirstName string `json:"first_name"`
	} `json:"chat"`
	// PinnedMessage is set on the note Telegram writes when something is pinned.
	PinnedMessage *struct {
		ID int64 `json:"message_id"`
	} `json:"pinned_message"`
	ThreadID int64 `json:"message_thread_id"`
	IsTopic  bool  `json:"is_topic_message"`
}

// hide removes the token, which is part of every request address.
func (c client) hide(s string) string {
	if c.token == "" {
		return s
	}
	_, secret, _ := strings.Cut(c.token, ":")
	s = strings.ReplaceAll(s, c.token, "***")
	if secret != "" {
		s = strings.ReplaceAll(s, secret, "***")
	}
	return s
}

func (c client) call(ctx context.Context, method string, params, result any) error {
	// The cause is rewritten, not wrapped: a *url.Error keeps the address.
	fail := func(err error) error { return errors.New(c.hide(fmt.Sprintf("Telegram %s: %v", method, err))) }
	body, err := json.Marshal(params)
	if err != nil {
		return fail(err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/bot"+c.token+"/"+method, bytes.NewReader(body))
	if err != nil {
		return fail(err)
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := httpClient.Do(req)
	if err != nil {
		return fail(err)
	}
	defer res.Body.Close()
	var answer struct {
		OK          bool            `json:"ok"`
		Result      json.RawMessage `json:"result"`
		Code        int             `json:"error_code"`
		Description string          `json:"description"`
		Parameters  struct {
			RetryAfter int   `json:"retry_after"`
			MigrateTo  int64 `json:"migrate_to_chat_id"`
		} `json:"parameters"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxAnswer)).Decode(&answer); err != nil {
		return fail(fmt.Errorf("HTTP %d: %w", res.StatusCode, err))
	}
	if !answer.OK {
		return &APIError{answer.Code, c.hide(answer.Description),
			time.Duration(answer.Parameters.RetryAfter) * time.Second, answer.Parameters.MigrateTo}
	}
	if result == nil {
		return nil
	}
	if err := json.Unmarshal(answer.Result, result); err != nil {
		return fail(err)
	}
	return nil
}

func (c client) getMe(ctx context.Context) (string, error) {
	var me struct {
		Username string `json:"username"`
	}
	err := c.call(ctx, "getMe", struct{}{}, &me)
	return me.Username, err
}

// getUpdates asks without waiting: it runs in the same loop that sends.
func (c client) getUpdates(ctx context.Context, offset int64) ([]update, error) {
	var out []update
	err := c.call(ctx, "getUpdates", map[string]any{"offset": offset, "timeout": 0,
		"allowed_updates": []string{"message", "channel_post"}}, &out)
	return out, err
}

// sendMessage returns the ID the chat knows the message by.
func (c client) sendMessage(ctx context.Context, chat, thread int64, text string) (int64, error) {
	return c.send(ctx, chat, thread, text, "", 0)
}

// sendHTML is sendMessage for a text with tags: bold and times that show in the reader's own zone.
// reply, when not 0, is the message this one answers.
func (c client) sendHTML(ctx context.Context, chat, thread int64, text string, reply int64) (int64, error) {
	return c.send(ctx, chat, thread, text, "HTML", reply)
}

func (c client) send(ctx context.Context, chat, thread int64, text, mode string, reply int64) (int64, error) {
	params := map[string]any{"chat_id": chat, "text": text}
	if mode != "" {
		params["parse_mode"] = mode
	}
	if reply != 0 {
		params["reply_parameters"] = map[string]any{"message_id": reply, "allow_sending_without_reply": true}
	}
	if thread != 0 {
		params["message_thread_id"] = thread
	}
	var sent struct {
		ID int64 `json:"message_id"`
	}
	err := c.call(ctx, "sendMessage", params, &sent)
	return sent.ID, err
}

func (c client) deleteMessage(ctx context.Context, chat, message int64) error {
	return c.call(ctx, "deleteMessage", map[string]any{"chat_id": chat, "message_id": message}, nil)
}

func (c client) editMessage(ctx context.Context, chat, message int64, text string) error {
	return c.call(ctx, "editMessageText", map[string]any{"chat_id": chat, "message_id": message, "text": text}, nil)
}

func (c client) editHTML(ctx context.Context, chat, message int64, text string) error {
	return c.call(ctx, "editMessageText", map[string]any{"chat_id": chat, "message_id": message, "text": text, "parse_mode": "HTML"}, nil)
}

func (c client) pinMessage(ctx context.Context, chat, message int64) error {
	return c.call(ctx, "pinChatMessage", map[string]any{"chat_id": chat, "message_id": message, "disable_notification": true}, nil)
}

func (c client) unpinMessage(ctx context.Context, chat, message int64) error {
	return c.call(ctx, "unpinChatMessage", map[string]any{"chat_id": chat, "message_id": message}, nil)
}
