package api

import (
	"context"
	"io"
	"net/http"

	"github.com/Vide0Master/viy/internal/aggregator/db"
)

// Looking needs no session: the sign-in page wears the same colours and name.
func (o Options) appearanceRoutes(mux *http.ServeMux, changes *changer) {
	mux.HandleFunc("GET /api/appearance", func(w http.ResponseWriter, r *http.Request) {
		a, err := o.DB.Appearance(r.Context())
		if err != nil {
			writeError(w, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, a)
	})
	mux.HandleFunc("GET /api/brand/{kind}", func(w http.ResponseWriter, r *http.Request) {
		data, typ, err := o.DB.Image(r.Context(), r.PathValue("kind"))
		if err != nil {
			writeError(w, err)
			return
		}
		w.Header().Set("Content-Type", typ)
		// The page asks by version, so a new picture has a new address.
		if r.URL.Query().Has("v") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		_, _ = w.Write(data) // fails only when the client is gone
	})
	done := func(w http.ResponseWriter, err error) {
		if err != nil {
			writeError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
	mux.Handle("PUT /api/appearance", o.protect(func(w http.ResponseWriter, r *http.Request) {
		var a db.Appearance
		if !decode(w, r, 4096, &a) {
			return
		}
		done(w, o.DB.SaveAppearance(r.Context(), a))
	}))
	mux.Handle("PUT /api/brand/{kind}", o.protect(func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, db.MaxImage))
		if err != nil {
			writeCode(w, http.StatusBadRequest, "bad_request")
			return
		}
		// A service's picture is part of what the monitor shows visitors.
		done(w, changes.change(r.Context(), func(ctx context.Context) error { return o.DB.SaveImage(ctx, r.PathValue("kind"), data) }))
	}))
	mux.Handle("DELETE /api/brand/{kind}", o.protect(func(w http.ResponseWriter, r *http.Request) {
		done(w, changes.change(r.Context(), func(ctx context.Context) error { return o.DB.DeleteImage(ctx, r.PathValue("kind")) }))
	}))
}
