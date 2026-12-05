package api

import "net/http"

// versions adds the admin's routes for releases; visitors learn nothing from them.
func (o Options) versions(mux *http.ServeMux) {
	route := func(pattern string, do func(http.ResponseWriter, *http.Request) (answer any, ok bool)) {
		mux.Handle(pattern, o.protect(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			if answer, ok := do(w, r); ok {
				writeJSON(w, http.StatusOK, answer)
			}
		}))
	}
	view := func(w http.ResponseWriter, err error) (any, bool) {
		if err != nil {
			writeError(w, err)
			return nil, false
		}
		return o.Updates.View(), true
	}
	route("GET /api/updates", func(w http.ResponseWriter, _ *http.Request) (any, bool) { return view(w, nil) })
	route("PUT /api/updates", func(w http.ResponseWriter, r *http.Request) (any, bool) {
		var body struct{ Enabled *bool }
		if !decode(w, r, maxBody, &body) {
			return nil, false
		}
		if body.Enabled == nil { // an empty request must not turn anything off
			writeCode(w, http.StatusBadRequest, "bad_request")
			return nil, false
		}
		return view(w, o.Updates.SetEnabled(r.Context(), *body.Enabled))
	})
	route("POST /api/updates/check", func(w http.ResponseWriter, r *http.Request) (any, bool) {
		return view(w, o.Updates.Check(r.Context()))
	})
	route("GET /api/updates/changelog", func(http.ResponseWriter, *http.Request) (any, bool) {
		return map[string]string{"text": o.Updates.Changelog()}, true
	})
}
