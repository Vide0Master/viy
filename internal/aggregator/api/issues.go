package api

import (
	"net/http"

	"github.com/Vide0Master/viy/internal/aggregator/db"
	"github.com/Vide0Master/viy/internal/aggregator/issues"
)

// issueRoutes adds what is wrong now and when to warn of a filling server.
func (o Options) issueRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/issues", o.protect(func(w http.ResponseWriter, r *http.Request) {
		limits, err := o.DB.Limits(r.Context())
		if err != nil {
			writeError(w, err)
			return
		}
		list := []issues.Issue{}
		if o.Issues != nil {
			list = o.Issues.List(r.Context())
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, map[string]any{"issues": list, "limits": limits})
	}))
	mux.Handle("PUT /api/issues/limits", o.protect(func(w http.ResponseWriter, r *http.Request) {
		var limits db.Limits
		if !decode(w, r, maxBody, &limits) {
			return
		}
		if err := o.DB.SaveLimits(r.Context(), limits); err != nil {
			writeError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
}
