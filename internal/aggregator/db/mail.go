package db

import (
	"context"
	"net"
	"net/mail"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Mail is how letters leave. The password has to be kept as it is: signing in needs it.
type Mail struct {
	Server   string `json:"server"`
	Port     int    `json:"port"`
	Security string `json:"security"` // "starttls", "tls" or "none"
	Login    string `json:"login"`
	Password string `json:"password"`
	From     string `json:"from"`
	// Name signs the letters; "" is "Viy".
	Name string `json:"name"`
	// Subscriptions lets visitors follow incidents and maintenance by mail.
	Subscriptions bool `json:"subscriptions"`
	// PageURL starts the links in letters. It is typed by the admin, so no
	// request can choose where a password reset link leads.
	PageURL string `json:"pageUrl"`
}

var mailHost = regexp.MustCompile(`^[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)*$`)

// Mail returns the settings; without any, Server is empty.
func (d *DB) Mail(ctx context.Context) (Mail, error) {
	var m Mail
	err := d.setting(ctx, "mail", &m)
	return m, err
}

// SaveMail stores m. An empty password keeps the stored one, but only for the
// same server, login and encryption: it must not be handed to anyone else.
func (d *DB) SaveMail(ctx context.Context, m Mail) error {
	m.Server, m.Login, m.From = strings.TrimSpace(m.Server), strings.TrimSpace(m.Login), strings.TrimSpace(m.From)
	m.PageURL = strings.TrimRight(strings.TrimSpace(m.PageURL), "/")
	switch {
	case len(m.Server) > 253 || !mailHost.MatchString(m.Server) && net.ParseIP(m.Server) == nil:
		return Invalid{"server"}
	case m.Port < 1 || m.Port > 65535:
		return Invalid{"port"}
	case !slices.Contains([]string{"starttls", "tls", "none"}, m.Security):
		return Invalid{"security"}
	case len(m.Login) > 254 || strings.ContainsFunc(m.Login, unicode.IsControl):
		return Invalid{"login"}
	case len(m.Password) > 512:
		return Invalid{"password"}
	}
	from, err := mail.ParseAddress(m.From)
	if err != nil || strings.ContainsFunc(m.From, unicode.IsControl) {
		return Invalid{"from"}
	}
	// A name typed into the address, as before there was a field for it, moves there.
	if m.Name = strings.TrimSpace(m.Name); m.Name == "" {
		m.Name = from.Name
	}
	if from.Name != "" {
		m.From = from.Address
	}
	if utf8.RuneCountInString(m.Name) > maxName || strings.ContainsFunc(m.Name, unicode.IsControl) {
		return Invalid{"name"}
	}
	if !pageURL(m.PageURL) {
		return Invalid{"pageUrl"}
	}
	if m.Login == "" {
		m.Password = ""
	} else if m.Password == "" {
		old, err := d.Mail(ctx)
		if err != nil {
			return err
		}
		if old.Password == "" || old.Server != m.Server || old.Login != m.Login || old.Security != m.Security {
			return Invalid{"password"}
		}
		m.Password = old.Password
	}
	if !m.Subscriptions {
		if err := d.DropSubscribers(ctx); err != nil {
			return err
		}
	}
	return d.saveSetting(ctx, "mail", m)
}

// pageURL accepts HTTPS addresses, and plain HTTP only on the machine itself.
func pageURL(s string) bool {
	u, err := url.Parse(s)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || strings.ContainsAny(s, " \t\r\n#?") {
		return false
	}
	local := u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback()
	return u.Scheme == "https" || u.Scheme == "http" && local
}

func (d *DB) DeleteMail(ctx context.Context) error {
	if err := d.DropSubscribers(ctx); err != nil {
		return err
	}
	_, err := d.SQL.ExecContext(ctx, `DELETE FROM settings WHERE key = 'mail'`)
	return err
}
