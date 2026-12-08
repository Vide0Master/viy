package api

import (
	"errors"
	"testing"
	"time"

	"github.com/Vide0Master/viy/internal/aggregator/issues"
)

func TestIssuesLimitsAndAddresses(t *testing.T) {
	board := &issues.Board{Now: time.Now}
	e := setupWith(t, func(o *Options) { o.Issues = board })
	for _, call := range [][2]string{{"GET", "/api/issues"}, {"PUT", "/api/issues/limits"}, {"PUT", "/api/agents/alpha/address"}} {
		if res, _ := e.do(t, call[0], call[1], `{}`); res.StatusCode != 401 {
			t.Fatal(call, res.StatusCode)
		}
	}
	e.register(t)
	e.createAgent(t, "alpha")
	board.Report("backup", "", errors.New("disk full"))
	e.expect(t, "GET", "/api/issues", "", 200, `"detail":"disk full"`)
	e.expect(t, "GET", "/api/issues", "", 200, `"limits":{"disk":90,"memory":90,"cpu":90}`)
	e.expect(t, "PUT", "/api/issues/limits", `{"disk":101}`, 400, "disk")
	e.expect(t, "PUT", "/api/issues/limits", `{"disk":80,"memory":0,"cpu":0}`, 204, "")
	e.expect(t, "GET", "/api/issues", "", 200, `"limits":{"disk":80,"memory":0,"cpu":0}`)
	e.expect(t, "PUT", "/api/agents/alpha/address", `{"address":"host.example"}`, 400, "address")
	e.expect(t, "PUT", "/api/agents/alpha/address", `{"address":"10.0.0.7"}`, 204, "")
	e.expect(t, "GET", "/api/agents", "", 200, `"Bound":"10.0.0.7"`)
	e.expect(t, "PUT", "/api/agents/beta/address", `{"address":""}`, 404, "")
}
