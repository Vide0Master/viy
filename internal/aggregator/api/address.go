package api

import (
	"net/http"

	"github.com/Vide0Master/viy/internal/aggregator/hub"
)

type agentView struct {
	hub.AgentStatus
	Bound string // the address the key is bound to
}

func (o Options) listAgents(w http.ResponseWriter, r *http.Request) {
	out := []agentView{}
	for _, a := range o.Hub.Agents() {
		bound, err := o.DB.AgentAddress(r.Context(), a.Name)
		if err != nil {
			writeError(w, err)
			return
		}
		out = append(out, agentView{a, bound})
	}
	writeJSON(w, http.StatusOK, out)
}

func (o Options) bindAgent(w http.ResponseWriter, r *http.Request) {
	var body struct{ Address string }
	if !decode(w, r, maxBody, &body) {
		return
	}
	name := r.PathValue("agent")
	if err := o.DB.SetAgentAddress(r.Context(), name, body.Address); err != nil {
		writeError(w, err)
		return
	}
	// A stream already open is judged again.
	o.Hub.Kick(name)
	w.WriteHeader(http.StatusNoContent)
}
