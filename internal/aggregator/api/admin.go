package api

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"strconv"

	"github.com/Vide0Master/viy/internal/aggregator/auth"
	"github.com/Vide0Master/viy/internal/aggregator/db"
	"github.com/Vide0Master/viy/internal/aggregator/notify"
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
	{auth.ErrBadReset, 401, "bad_reset"},
	{auth.ErrBadEmail, 400, "bad_email"},
	{auth.ErrPasswordLength, 400, "password_length"},
	{auth.ErrAlreadySetUp, 409, "already_set_up"},
	{db.ErrBadName, 400, "bad_name"},
	{db.ErrExists, 409, "exists"},
	{db.ErrNotFound, 404, "not_found"},
	{db.ErrBuiltin, 409, "builtin"},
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
			"canLogin": o.canLogin(r), "canReset": o.canReset(r), "version": version.Version})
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
		// Read first: after the agent exists its key must not be lost to an error.
		server, _, err := o.agentAddress(r.Context())
		if err != nil {
			writeError(w, err)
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
			"config": fmt.Sprintf("server: %s\ntoken: %s\nfingerprint: %s\n", server, token, o.Fingerprint)})
	}))
	mux.Handle("GET /api/connection", o.protect(func(w http.ResponseWriter, r *http.Request) {
		address, port, err := o.agentAddress(r.Context())
		if err != nil {
			writeError(w, err)
			return
		}
		_, inner, _ := net.SplitHostPort(o.Server) // checked at start
		n, _ := strconv.Atoi(inner)
		writeJSON(w, http.StatusOK, map[string]any{"address": address, "inner": n, "port": port})
	}))
	mux.Handle("PUT /api/connection", o.protect(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Port int `json:"port"`
		}
		if !decode(w, r, maxBody, &body) {
			return
		}
		if err := o.DB.SaveAgentPort(r.Context(), body.Port); err != nil {
			writeError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.Handle("PUT /api/agents/{agent}/name", o.protect(func(w http.ResponseWriter, r *http.Request) {
		c, ok := readBody(w, r)
		if !ok {
			return
		}
		old := r.PathValue("agent")
		// Its checks name the new agent, so this changes the configuration.
		changes.finish(w, changes.change(r.Context(), func(ctx context.Context) error {
			if err := o.DB.RenameAgent(ctx, old, c.Name); err != nil {
				return err
			}
			// The streams reconnect with the same key and are known by the new name.
			o.Hub.Remove(old)
			o.Hub.Add(c.Name)
			return nil
		}))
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

// agentAddress is what a new agent is told to connect to, and the port set in its place.
func (o Options) agentAddress(ctx context.Context) (string, int, error) {
	port, err := o.DB.AgentPort(ctx)
	if err != nil || port == 0 {
		return o.Server, port, err
	}
	host, _, err := net.SplitHostPort(o.Server)
	return net.JoinHostPort(host, strconv.Itoa(port)), port, err
}
