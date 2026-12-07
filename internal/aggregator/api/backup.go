package api

import (
	"context"
	"net/http"
	"path/filepath"
	"time"

	"github.com/Vide0Master/viy/internal/aggregator/db"
)

// Room for the pictures, which a file holds as text.
const maxImportBody = 1<<20 + 3*db.MaxImage*4/3

func (c *changer) backupRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/config/export", c.protect(func(w http.ResponseWriter, r *http.Request) {
		e, err := c.DB.Export(r.Context())
		if err != nil {
			writeError(w, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Disposition", `attachment; filename="viy-config.json"`)
		writeJSON(w, http.StatusOK, e)
	}))
	mux.Handle("POST /api/config/import", c.protect(func(w http.ResponseWriter, r *http.Request) {
		var e db.Exported
		if !decode(w, r, maxImportBody, &e) {
			return
		}
		missing := []string{}
		err := c.change(r.Context(), func(ctx context.Context) error {
			// A restore overwrites much at once: the database as it was is kept.
			// shortcut: these copies are never removed; restores are rare.
			if c.Backups != "" {
				name := "before-restore-" + time.Now().UTC().Format("2006-01-02-150405.000") + ".db"
				if err := c.DB.Copy(ctx, filepath.Join(c.Backups, name)); err != nil {
					return err
				}
			}
			lost, err := c.DB.Restore(ctx, e)
			missing = append(missing, lost...)
			return err
		})
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"missingAgents": missing})
	}))
}
