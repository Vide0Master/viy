package api

import "testing"

// Behind a port forward agents must be told another port than the one listened on.
func TestExternalPortGoesIntoNewAgentConfigs(t *testing.T) {
	e := setup(t)
	e.expect(t, "GET", "/api/connection", "", 401, "")
	e.expect(t, "PUT", "/api/connection", `{"port":1}`, 401, "")
	e.register(t)
	e.expect(t, "GET", "/api/connection", "", 200, `{"address":"viy.example.com:9443","inner":9443,"port":0}`)
	for _, bad := range []string{`{"port":-1}`, `{"port":65536}`} {
		e.expect(t, "PUT", "/api/connection", bad, 400, `"port"`)
	}
	e.expect(t, "PUT", "/api/connection", `{"port":19443}`, 204, "")
	e.expect(t, "GET", "/api/connection", "", 200, `{"address":"viy.example.com:19443","inner":9443,"port":19443}`)
	e.expect(t, "POST", "/api/agents", `{"name":"beta"}`, 201, `server: viy.example.com:19443\n`)
	e.expect(t, "PUT", "/api/connection", `{"port":0}`, 204, "")
	e.expect(t, "POST", "/api/agents", `{"name":"gamma"}`, 201, `server: viy.example.com:9443\n`)
}
