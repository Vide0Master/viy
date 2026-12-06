package api

import (
	"context"
	"log"
	"net/http"

	viyv1 "github.com/Vide0Master/viy/gen/viy/v1"
	"github.com/Vide0Master/viy/internal/aggregator/db"
)

// Dictated gives the hub what the administrator set for an agent; nil is nothing.
func Dictated(d *db.DB) func(context.Context, string) *viyv1.Settings {
	return func(ctx context.Context, agent string) *viyv1.Settings {
		s, err := d.AgentSettings(ctx, agent)
		if err != nil {
			log.Printf("agent settings: %v", err)
		}
		if s == nil || err != nil {
			return nil
		}
		return &viyv1.Settings{Server: s.Server, Fingerprint: s.Fingerprint, IntervalS: uint32(s.Interval),
			Host: s.Host, Checks: s.Checks, Docker: s.Docker, DockerExclude: s.DockerExclude}
	}
}

func asStored(s *viyv1.Settings) *db.AgentSettings {
	if s == nil {
		return nil
	}
	return &db.AgentSettings{Server: s.Server, Fingerprint: s.Fingerprint, Interval: int(s.IntervalS),
		Host: s.Host, Checks: s.Checks, Docker: s.Docker, DockerExclude: append([]string{}, s.DockerExclude...)}
}

func (o Options) agentSettingsRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/agents/{agent}/settings", o.protect(func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("agent")
		agent, ok := o.Hub.Reported(name)
		if !ok {
			writeError(w, db.ErrNotFound)
			return
		}
		dictated, err := o.DB.AgentSettings(r.Context(), name)
		if err != nil {
			writeError(w, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, struct {
			Reported *db.AgentSettings `json:"reported"`
			Dictated *db.AgentSettings `json:"dictated"`
			Error    string            `json:"error"`
		}{asStored(agent.Settings), dictated, agent.SettingsError})
	}))
	mux.Handle("PUT /api/agents/{agent}/settings", o.protect(func(w http.ResponseWriter, r *http.Request) {
		var s db.AgentSettings
		if !decode(w, r, maxConfigBody, &s) {
			return
		}
		if err := o.DB.SaveAgentSettings(r.Context(), r.PathValue("agent"), &s); err != nil {
			writeError(w, err)
			return
		}
		o.Hub.Refresh()
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.Handle("DELETE /api/agents/{agent}/settings", o.protect(func(w http.ResponseWriter, r *http.Request) {
		if err := o.DB.DeleteAgentSettings(r.Context(), r.PathValue("agent")); err != nil {
			writeError(w, err)
			return
		}
		o.Hub.Refresh()
		w.WriteHeader(http.StatusNoContent)
	}))
}
