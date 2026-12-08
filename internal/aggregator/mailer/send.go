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

// Letter is one message to one address. HTML is optional; Text always goes.
type Letter struct{ To, Subject, Text, HTML string }

// Send delivers one plain text letter.
func Send(ctx context.Context, m db.Mail, to, subject, body string) error {
	return SendLetter(ctx, m, Letter{To: to, Subject: subject, Text: body})
}

// SendLetter delivers one letter. With "starttls" it refuses to go on
// unencrypted if the server does not offer it.
func SendLetter(ctx context.Context, m db.Mail, l Letter) error {
	to := l.To
	from, err := mail.ParseAddress(m.From)
	if err != nil {
		return fmt.Errorf("sender: %w", err)
	}
	if m.Name != "" {
		from.Name = m.Name
	} else if from.Name == "" {
		from.Name = "Viy"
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
	if _, err := w.Write(compose(from, l)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

func compose(from *mail.Address, l Letter) []byte {
	var out strings.Builder
	id := make([]byte, 16)
	_, _ = rand.Read(id)
	domain := from.Address[strings.LastIndex(from.Address, "@")+1:]
	for _, header := range [][2]string{
		{"From", from.String()},
		{"To", (&mail.Address{Address: l.To}).String()},
		{"Subject", mime.QEncoding.Encode("utf-8", l.Subject)},
		{"Date", time.Now().Format(time.RFC1123Z)},
		{"Message-ID", fmt.Sprintf("<%x@%s>", id, domain)},
		{"MIME-Version", "1.0"},
	} {
		out.WriteString(header[0] + ": " + header[1] + "\r\n")
	}
	if l.HTML == "" {
		part(&out, "text/plain", l.Text)
		return []byte(out.String())
	}
	// The last of the alternatives is the one preferred.
	boundary := fmt.Sprintf("viy-%x", id)
	out.WriteString("Content-Type: multipart/alternative; boundary=\"" + boundary + "\"\r\n\r\n--" + boundary + "\r\n")
	part(&out, "text/plain", l.Text)
	out.WriteString("--" + boundary + "\r\n")
	part(&out, "text/html", l.HTML)
	out.WriteString("--" + boundary + "--\r\n")
	return []byte(out.String())
}

// part writes the headers and the encoded body of one kind of the letter.
func part(out *strings.Builder, kind, body string) {
	out.WriteString("Content-Type: " + kind + "; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n\r\n")
	encoded := base64.StdEncoding.EncodeToString([]byte(strings.ReplaceAll(body, "\n", "\r\n")))
	for len(encoded) > lineLength {
		out.WriteString(encoded[:lineLength] + "\r\n")
		encoded = encoded[lineLength:]
	}
	out.WriteString(encoded + "\r\n")
}
