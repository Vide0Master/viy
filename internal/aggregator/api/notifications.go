package api

import (
	"net/http"
)

// notifications adds the admin's routes for Telegram; each answers with the settings as they are now.
func (o Options) notifications(mux *http.ServeMux) {
	route := func(pattern string, do func(http.ResponseWriter, *http.Request) (ok bool)) {
		mux.Handle(pattern, o.protect(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			if do(w, r) {
				writeJSON(w, http.StatusOK, o.Notify.View())
			}
		}))
	}
	done := func(w http.ResponseWriter, err error) bool {
		if err != nil {
			writeError(w, err)
		}
		return err == nil
	}
	route("GET /api/telegram", func(http.ResponseWriter, *http.Request) bool { return true })
	route("PUT /api/telegram/token", func(w http.ResponseWriter, r *http.Request) bool {
		var body struct{ Token string }
		return decode(w, r, maxBody, &body) && done(w, o.Notify.SetToken(r.Context(), body.Token))
	})
	route("DELETE /api/telegram/token", func(w http.ResponseWriter, r *http.Request) bool {
		return done(w, o.Notify.DeleteToken(r.Context()))
	})
	route("PUT /api/telegram/language", func(w http.ResponseWriter, r *http.Request) bool {
		var body struct{ Language string }
		return decode(w, r, maxBody, &body) && done(w, o.Notify.SetLanguage(r.Context(), body.Language))
	})
	route("POST /api/telegram/bind", func(w http.ResponseWriter, _ *http.Request) bool {
		return done(w, o.Notify.StartBinding())
	})
	route("POST /api/telegram/test", func(w http.ResponseWriter, r *http.Request) bool {
		return done(w, o.Notify.Test(r.Context()))
	})
	route("POST /api/telegram/admin/bind", func(w http.ResponseWriter, _ *http.Request) bool {
		return done(w, o.Notify.StartAdminBinding())
	})
	route("POST /api/telegram/admin/test", func(w http.ResponseWriter, r *http.Request) bool {
		return done(w, o.Notify.TestAdmin(r.Context()))
	})
	route("DELETE /api/telegram/admin", func(w http.ResponseWriter, r *http.Request) bool {
		return done(w, o.Notify.UnbindAdmin(r.Context()))
	})
	route("DELETE /api/telegram/chat", func(w http.ResponseWriter, r *http.Request) bool {
		return done(w, o.Notify.Unbind(r.Context()))
	})
}
