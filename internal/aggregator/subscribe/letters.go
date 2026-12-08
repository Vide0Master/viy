package subscribe

import (
	"html/template"
	"strconv"
	"strings"
	"time"

	"github.com/Vide0Master/viy/internal/aggregator/db"
	"github.com/Vide0Master/viy/internal/aggregator/mailer"
)

type words struct {
	incident, maintenance                      string
	confirm, confirmIntro, confirmHint         string
	open, unsubscribe, why, starts, until, end string
	headings                                   map[string]string
}

var languages = map[string]words{
	"en": {"incident", "maintenance", "Confirm", "Confirm that you want to follow it by mail.", "If you did not ask for this, ignore the letter: nothing more will come.",
		"Open the status page", "Unsubscribe", "You get this because you follow this event.", "Starts", "Until", "until finished",
		map[string]string{"reported": "Reported", "investigating": "Investigating", "identified": "Cause found", "monitoring": "Monitoring", "resolved": "Resolved",
			"started": "Work has started", "moved": "The time has changed", "message": "News", "finished": "Work is finished", "cancelled": "Cancelled"}},
	"uk": {"інцидент", "обслуговування", "Підтвердити", "Підтвердіть, що хочете стежити за цим поштою.", "Якщо ви цього не просили, не зважайте на лист: більше нічого не надійде.",
		"Відкрити сторінку стану", "Відписатися", "Ви отримали цей лист, бо стежите за цією подією.", "Початок", "До", "до завершення",
		map[string]string{"reported": "Повідомлено", "investigating": "Розслідуємо", "identified": "Причину знайдено", "monitoring": "Спостерігаємо", "resolved": "Вирішено",
			"started": "Роботи почалися", "moved": "Терміни змінилися", "message": "Повідомлення", "finished": "Роботи завершено", "cancelled": "Скасовано"}},
	"ru": {"инцидент", "техобслуживание", "Подтвердить", "Подтвердите, что хотите следить за этим по почте.", "Если вы этого не просили, не обращайте внимания на письмо: больше ничего не придёт.",
		"Открыть страницу статуса", "Отписаться", "Вы получили это письмо, потому что следите за этим событием.", "Начало", "До", "до завершения",
		map[string]string{"reported": "Сообщено", "investigating": "Расследуем", "identified": "Причина найдена", "monitoring": "Наблюдаем", "resolved": "Решён",
			"started": "Работы начались", "moved": "Сроки изменились", "message": "Сообщение", "finished": "Работы завершены", "cancelled": "Отменено"}},
}

func spoken(language string) words {
	if w, ok := languages[language]; ok {
		return w
	}
	return languages["en"]
}

// The colour of the mark beside a heading.
var marks = map[string]template.CSS{
	"reported": "#ea580c", "investigating": "#ea580c", "identified": "#ea580c", "monitoring": "#2563eb", "resolved": "#16a34a",
	"started": "#2563eb", "moved": "#ea580c", "message": "#2563eb", "finished": "#16a34a", "cancelled": "#64748b",
}

type page struct {
	Language, Title, Logo, Name, Heading, Text, When, Button, Hint string
	Link, UnsubscribeLink, Unsubscribe                             string
	Mark, Accent, OnAccent                                         template.CSS
}

// Light by default; programs that follow the system's theme get the dark one.
var html = template.Must(template.New("letter").Parse(`<!doctype html>
<html lang="{{.Language}}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="color-scheme" content="light dark"><meta name="supported-color-schemes" content="light dark">
<style>
@media (prefers-color-scheme: dark) {
.page { background: #0b1020 !important; }
.card { background: #161d31 !important; border-color: #2a3350 !important; }
.ink { color: #e8ecf6 !important; }
.faint { color: #9aa5bf !important; }
}
</style></head>
<body class="page" style="margin:0;padding:24px 12px;background:#eef1f7;font-family:-apple-system,'Segoe UI',Roboto,Arial,sans-serif;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:560px;margin:0 auto;">
<tr><td style="padding:0 4px 14px;">{{if .Logo}}<img src="{{.Logo}}" alt="" height="32" style="height:32px;vertical-align:middle;margin-right:10px;">{{end}}<span class="ink" style="font-size:18px;font-weight:700;color:#0f172a;vertical-align:middle;">{{.Title}}</span></td></tr>
<tr><td class="card" style="background:#ffffff;border:1px solid #e2e8f0;border-radius:16px;padding:22px;">
{{if .Heading}}<div class="ink" style="font-size:13px;font-weight:700;letter-spacing:.04em;text-transform:uppercase;color:#0f172a;"><span style="display:inline-block;width:10px;height:10px;border-radius:10px;background:{{.Mark}};margin-right:8px;"></span>{{.Heading}}</div>{{end}}
<div class="ink" style="font-size:20px;font-weight:700;color:#0f172a;margin-top:8px;">{{.Name}}</div>
{{if .When}}<div class="faint" style="font-size:13px;color:#64748b;margin-top:6px;">{{.When}}</div>{{end}}
{{if .Text}}<div class="ink" style="font-size:15px;line-height:1.5;color:#1e293b;margin-top:12px;white-space:pre-line;">{{.Text}}</div>{{end}}
<div style="margin-top:20px;"><a href="{{.Link}}" style="display:inline-block;background:{{.Accent}};color:{{.OnAccent}};text-decoration:none;font-weight:600;font-size:15px;padding:11px 22px;border-radius:999px;">{{.Button}}</a></div>
</td></tr>
<tr><td class="faint" style="padding:14px 4px;font-size:12px;line-height:1.5;color:#64748b;">{{.Hint}}{{if .UnsubscribeLink}} <a class="faint" href="{{.UnsubscribeLink}}" style="color:#64748b;">{{.Unsubscribe}}</a>{{end}}</td></tr>
</table></body></html>`))

// frame fills in what every letter of this page looks like.
func frame(m db.Mail, look db.Appearance, language string) page {
	p := page{Language: language, Title: look.Title, Accent: "#2563eb", OnAccent: "#ffffff"}
	if p.Title == "" {
		p.Title = "Viy"
	}
	if v := look.Images["logo"]; v != "" {
		p.Logo = m.PageURL + "/api/brand/logo?v=" + v
	}
	if rgb, err := strconv.ParseUint(strings.TrimPrefix(look.Accent, "#"), 16, 32); err == nil && len(look.Accent) == 7 {
		p.Accent = template.CSS(look.Accent) // the database takes only #rrggbb
		if 299*(rgb>>16)+587*(rgb>>8&0xff)+114*(rgb&0xff) > 150_000 {
			p.OnAccent = "#0f172a"
		}
	}
	return p
}

func render(to, subject string, p page) (mailer.Letter, error) {
	var out strings.Builder
	if err := html.Execute(&out, p); err != nil {
		return mailer.Letter{}, err
	}
	var text []string
	for _, line := range []string{p.Heading, p.Name, p.When, p.Text, p.Button + ": " + p.Link, p.Hint} {
		if line != "" {
			text = append(text, line)
		}
	}
	if p.UnsubscribeLink != "" {
		text = append(text, p.Unsubscribe+": "+p.UnsubscribeLink)
	}
	return mailer.Letter{To: to, Subject: subject, Text: strings.Join(text, "\n\n"), HTML: out.String()}, nil
}

func subject(title, kind, name string, w words) string {
	if kind == "incident" {
		return title + " — " + w.incident + " «" + name + "»"
	}
	return title + " — " + w.maintenance + " «" + name + "»"
}

// The token rides after "#", which browsers do not send to servers or logs.
func link(m db.Mail, action, token string) string {
	return m.PageURL + "/subscription#" + action + ":" + token
}

func confirmLetter(m db.Mail, look db.Appearance, f db.Subscriber) (mailer.Letter, error) {
	w := spoken(f.Language)
	p := frame(m, look, f.Language)
	p.Name, p.Text, p.Button, p.Hint = f.Told.Title, w.confirmIntro, w.confirm, w.confirmHint
	p.Link = link(m, "confirm", f.Token)
	return render(f.Email, subject(p.Title, f.Kind, f.Told.Title, w), p)
}

func newsLetter(m db.Mail, look db.Appearance, f db.Subscriber, n *news) (mailer.Letter, error) {
	w := spoken(f.Language)
	p := frame(m, look, f.Language)
	p.Name, p.Heading, p.Mark, p.Text = n.told.Title, w.headings[n.event], marks[n.event], n.text
	p.Button, p.Link = w.open, m.PageURL+"/"
	p.Hint, p.Unsubscribe = w.why, w.unsubscribe
	if !n.last {
		p.UnsubscribeLink = link(m, "unsubscribe", f.Token)
	}
	switch {
	case f.Kind == "incident":
		p.When = moment(n.at)
	case n.event == "started" || n.event == "moved":
		until := w.end
		if next, ok := n.m.Next(n.at); ok {
			until = moment(next.At)
		}
		p.When = w.starts + ": " + moment(n.m.Start) + " · " + w.until + ": " + until
	}
	return render(f.Email, subject(p.Title, f.Kind, n.told.Title, w), p)
}

// The server does not know where the reader is, so times say which zone they are in.
func moment(unix int64) string { return time.Unix(unix, 0).UTC().Format("2006-01-02 15:04 UTC") }

func firstWords(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	if r := []rune(s); len(r) > 60 {
		return strings.TrimSpace(string(r[:60])) + "…"
	}
	return strings.TrimSpace(s)
}

func joined(a, b string) string { return strings.TrimSpace(a + "\n\n" + b) }
