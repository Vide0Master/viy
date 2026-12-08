// Package mailer sends the aggregator's letters and guesses how to send them.
package mailer

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/Vide0Master/viy/internal/aggregator/db"
)

const (
	sendTimeout = 30 * time.Second
	lineLength  = 76
)

// Send delivers one plain text letter. With "starttls" it refuses to go on
// unencrypted if the server does not offer it.
func Send(ctx context.Context, m db.Mail, to, subject, body string) error {
	from, err := mail.ParseAddress(m.From)
	if err != nil {
		return fmt.Errorf("sender: %w", err)
	}
	if rcpt, err := mail.ParseAddress(to); err != nil || rcpt.Address != to || strings.ContainsFunc(to, unicode.IsControl) {
		return errors.New("not an email address")
	}
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort(m.Server, strconv.Itoa(m.Port)))
	if err != nil {
		return err
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	_ = conn.SetDeadline(deadline)
	config := &tls.Config{ServerName: m.Server}
	if m.Security == "tls" {
		conn = tls.Client(conn, config)
	}
	c, err := smtp.NewClient(conn, m.Server)
	if err != nil {
		return err
	}
	if m.Security == "starttls" {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return errors.New("the server does not offer STARTTLS")
		}
		if err := c.StartTLS(config); err != nil {
			return err
		}
	}
	if m.Login != "" {
		// shortcut: PLAIN only; add LOGIN if a provider that lacks PLAIN turns up.
		if err := c.Auth(smtp.PlainAuth("", m.Login, m.Password, m.Server)); err != nil {
			return err
		}
	}
	if err := c.Mail(from.Address); err != nil {
		return err
	}
	if err := c.Rcpt(to); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(letter(from, to, subject, body)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

func letter(from *mail.Address, to, subject, body string) []byte {
	var out strings.Builder
	id := make([]byte, 16)
	_, _ = rand.Read(id)
	domain := from.Address[strings.LastIndex(from.Address, "@")+1:]
	for _, header := range [][2]string{
		{"From", from.String()},
		{"To", (&mail.Address{Address: to}).String()},
		{"Subject", mime.QEncoding.Encode("utf-8", subject)},
		{"Date", time.Now().Format(time.RFC1123Z)},
		{"Message-ID", fmt.Sprintf("<%x@%s>", id, domain)},
		{"MIME-Version", "1.0"},
		{"Content-Type", "text/plain; charset=utf-8"},
		{"Content-Transfer-Encoding", "base64"},
	} {
		out.WriteString(header[0] + ": " + header[1] + "\r\n")
	}
	out.WriteString("\r\n")
	encoded := base64.StdEncoding.EncodeToString([]byte(strings.ReplaceAll(body, "\n", "\r\n")))
	for len(encoded) > lineLength {
		out.WriteString(encoded[:lineLength] + "\r\n")
		encoded = encoded[lineLength:]
	}
	out.WriteString(encoded + "\r\n")
	return []byte(out.String())
}
