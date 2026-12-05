package api

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"

	"github.com/Vide0Master/viy/internal/aggregator/auth"
	"github.com/Vide0Master/viy/internal/aggregator/db"
	"github.com/Vide0Master/viy/internal/aggregator/notify"
	"github.com/Vide0Master/viy/internal/aggregator/updates"
	"github.com/Vide0Master/viy/internal/version"
)

const (
	cookieName = "viy_session"
	maxBody    = 4 << 10
)

var errorCodes = []struct {
	err    error
	status int
	code   string
}{
	{auth.ErrWrongCredentials, 401, "wrong_credentials"},
	{auth.ErrWrongSecret, 401, "wrong_secret"},
	{auth.ErrNotSetUp, 401, "wrong_credentials"},
	{auth.ErrThrottled, 429, "throttled"},
	{auth.ErrBadEmail, 400, "bad_email"},
	{auth.ErrPasswordLength, 400, "password_length"},
	{auth.ErrAlreadySetUp, 409, "already_set_up"},
	{db.ErrBadName, 400, "bad_name"},
	{db.ErrExists, 409, "exists"},
	{db.ErrNotFound, 404, "not_found"},
	{db.ErrBuiltin, 409, "builtin"},
	{updates.ErrOff, 409, "checks_off"},
	{updates.ErrLocal, 409, "local_build"},
	{notify.ErrBadToken, 400, "bad_token"},
	{notify.ErrNoToken, 409, "no_token"},
	{notify.ErrNoChat, 409, "no_chat"},
	{notify.ErrTelegram, 502, "telegram"},
}

func writeCode(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}

func writeError(w http.ResponseWriter, err error) {
	var invalid db.Invalid
	if errors.As(err, &invalid) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid", "field": invalid.Field})
		return
	}
	for _, e := range errorCodes {
		if errors.Is(err, e.err) {
			writeCode(w, e.status, e.code)
			return
		}
	}
	log.Printf("admin API: %v", err)
	writeCode(w, http.StatusInternalServerError, "internal")
}

type credentials struct{ Secret, Email, Password, Name string }

func readBody(w http.ResponseWriter, r *http.Request) (c credentials, ok bool) {
	ok = decode(w, r, maxBody, &c)
	return c, ok
}

func session(r *http.Request) string {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return ""
	}
	return c.Value
}

func (o Options) loggedIn(r *http.Request) bool {
	s := session(r)
	return s != "" && o.Auth.Valid(r.Context(), s)
}

func (o Options) protect(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !o.loggedIn(r) {
			writeCode(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		next(w, r)
	})
}

// Secure only over HTTPS: on the machine itself the page is plain HTTP.
func (o Options) setCookie(w http.ResponseWriter, r *http.Request, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: o.secure(r)})
}

func (o Options) admin(mux *http.ServeMux, changes *changer) {
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"needsSetup": o.Auth.SetupSecret() != "", "loggedIn": o.loggedIn(r),
			"canLogin": o.canLogin(r), "version": version.Version})
	})
	enter := func(action func(*http.Request, credentials) (string, error)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			// A password or setup secret sent in the clear is already lost; say so.
			if !o.canLogin(r) {
				writeCode(w, http.StatusForbidden, "insecure")
				return
			}
			c, ok := readBody(w, r)
			if !ok {
				return
			}
			s, err := action(r, c)
			if err != nil {
				writeError(w, err)
				return
			}
			o.setCookie(w, r, s, int(auth.SessionTTL.Seconds()))
			w.WriteHeader(http.StatusNoContent)
		}
	}
	mux.HandleFunc("POST /api/setup", enter(func(r *http.Request, c credentials) (string, error) {
		return o.Auth.Setup(r.Context(), c.Secret, c.Email, c.Password)
	}))
	mux.HandleFunc("POST /api/login", enter(func(r *http.Request, c credentials) (string, error) {
		return o.Auth.Login(r.Context(), o.client(r), c.Email, c.Password)
	}))
	mux.Handle("POST /api/logout", o.protect(func(w http.ResponseWriter, r *http.Request) {
		if err := o.Auth.Logout(r.Context(), session(r)); err != nil {
			writeError(w, err)
			return
		}
		o.setCookie(w, r, "", -1)
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.Handle("POST /api/agents", o.protect(func(w http.ResponseWriter, r *http.Request) {
		c, ok := readBody(w, r)
		if !ok {
			return
		}
		token, err := o.DB.CreateAgent(r.Context(), c.Name)
		if err != nil {
			writeError(w, err)
			return
		}
		o.Hub.Add(c.Name)
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusCreated, map[string]string{"name": c.Name, "token": token,
			"config": fmt.Sprintf("server: %s\ntoken: %s\nfingerprint: %s\n", o.Server, token, o.Fingerprint)})
	}))
	mux.Handle("DELETE /api/agents/{agent}", o.protect(func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("agent")
		// Its checks are left without an agent, so this changes the configuration.
		changes.finish(w, changes.change(r.Context(), func(ctx context.Context) error {
			if err := o.DB.DeleteAgent(ctx, name); err != nil {
				return err
			}
			o.Hub.Remove(name)
			return nil
		}))
	}))
}
