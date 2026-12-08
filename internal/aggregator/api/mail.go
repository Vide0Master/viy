package api

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/Vide0Master/viy/internal/aggregator/db"
	"github.com/Vide0Master/viy/internal/aggregator/mailer"
)

type mailView struct {
	db.Mail
	Password    string `json:"password,omitempty"` // always empty: it hides the stored one
	HasPassword bool   `json:"hasPassword"`
}

var testLetter = [2]string{"Viy: test letter", "Mail from Viy works."}

var resetLetters = map[string][2]string{
	"en": {"Viy: new password", "Open this link within 30 minutes to set a new password:\n\n%s\n\nIf you did not ask for it, ignore this letter."},
	"uk": {"Viy: новий пароль", "Відкрийте це посилання протягом 30 хвилин, щоб задати новий пароль:\n\n%s\n\nЯкщо ви цього не просили, не зважайте на лист."},
	"ru": {"Viy: новый пароль", "Откройте эту ссылку в течение 30 минут, чтобы задать новый пароль:\n\n%s\n\nЕсли вы этого не просили, не обращайте внимания на письмо."},
}

// canReset says a forgotten password can be replaced by mail.
func (o Options) canReset(r *http.Request) bool {
	m, err := o.DB.Mail(r.Context())
	return err == nil && m.Server != "" && o.Auth.SetupSecret() == "" && o.canLogin(r)
}

func (o Options) mailRoutes(mux *http.ServeMux) {
	if o.SendMail == nil {
		o.SendMail = mailer.Send
	}
	if o.DetectMail == nil {
		o.DetectMail = mailer.NewDetector().Detect
	}
	view := func(w http.ResponseWriter, r *http.Request) {
		m, err := o.DB.Mail(r.Context())
		if err != nil {
			writeError(w, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, mailView{Mail: m, HasPassword: m.Password != ""})
	}
	mux.Handle("GET /api/mail", o.protect(view))
	mux.Handle("PUT /api/mail", o.protect(func(w http.ResponseWriter, r *http.Request) {
		var m db.Mail
		if !decode(w, r, maxBody, &m) {
			return
		}
		if err := o.DB.SaveMail(r.Context(), m); err != nil {
			writeError(w, err)
			return
		}
		view(w, r)
	}))
	mux.Handle("DELETE /api/mail", o.protect(func(w http.ResponseWriter, r *http.Request) {
		if err := o.DB.DeleteMail(r.Context()); err != nil {
			writeError(w, err)
			return
		}
		view(w, r)
	}))
	mux.Handle("POST /api/mail/test", o.protect(func(w http.ResponseWriter, r *http.Request) {
		m, err := o.DB.Mail(r.Context())
		if err != nil {
			writeError(w, err)
			return
		}
		if m.Server == "" {
			writeCode(w, http.StatusConflict, "no_mail")
			return
		}
		to, err := o.Auth.Email(r.Context())
		if err != nil {
			writeError(w, err)
			return
		}
		if err := o.SendMail(r.Context(), m, to, testLetter[0], testLetter[1]); err != nil {
			// Only the admin reads this, and the server's own words are what helps.
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "mail", "detail": err.Error()})
			return
		}
		o.Issues.Report("mail", "", nil)
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.Handle("POST /api/mail/detect", o.protect(func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Email string }
		if !decode(w, r, maxBody, &body) {
			return
		}
		found, ok, err := o.DetectMail(r.Context(), body.Email)
		if errors.Is(err, mailer.ErrAddress) {
			err = db.Invalid{Field: "email"}
		}
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, struct {
			OK bool `json:"found"`
			mailer.Found
		}{ok, found})
	}))
	mux.HandleFunc("POST /api/password/forgot", o.forgot)
	mux.HandleFunc("POST /api/password/reset", func(w http.ResponseWriter, r *http.Request) {
		if !o.canLogin(r) {
			writeCode(w, http.StatusForbidden, "insecure")
			return
		}
		var body struct{ Token, Password string }
		if !decode(w, r, maxBody, &body) {
			return
		}
		if err := o.Auth.FinishReset(r.Context(), o.client(r), body.Token, body.Password); err != nil {
			writeError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

// forgot answers the same whatever address is asked about, and before any letter
// leaves, so neither the answer nor its timing tells who the administrator is.
func (o Options) forgot(w http.ResponseWriter, r *http.Request) {
	if !o.canLogin(r) {
		writeCode(w, http.StatusForbidden, "insecure")
		return
	}
	var body struct{ Email, Language string }
	if !decode(w, r, maxBody, &body) {
		return
	}
	m, err := o.DB.Mail(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	if m.Server != "" {
		token, err := o.Auth.StartReset(r.Context(), o.client(r), body.Email)
		if err != nil {
			writeError(w, err)
			return
		}
		if token != "" {
			go o.sendReset(m, token, body.Language)
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func (o Options) sendReset(m db.Mail, token, language string) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	text, ok := resetLetters[language]
	if !ok {
		text = resetLetters["en"]
	}
	to, err := o.Auth.Email(ctx)
	if err == nil {
		// The token rides after "#", which browsers do not send to servers or logs.
		err = o.SendMail(ctx, m, to, text[0], fmt.Sprintf(text[1], m.PageURL+"/admin/reset#"+token))
		o.Issues.Report("mail", "", err)
	}
	if err != nil {
		log.Printf("password reset: %v", err)
	}
}
