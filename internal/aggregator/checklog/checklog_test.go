package checklog

import (
	"testing"

	"github.com/Vide0Master/viy/internal/status"
)

func TestLevel(t *testing.T) {
	for _, c := range []struct {
		ok     bool
		effect status.Effect
		want   string
	}{
		{true, status.OK, "ok"},
		{true, "", "ok"},
		{true, status.Degraded, "warn"},
		{true, status.Outage, "error"},
		// A failed run is an error even while the status waits for more of them.
		{false, status.OK, "error"},
		{false, status.Outage, "error"},
	} {
		if got := Level(c.ok, c.effect); got != c.want {
			t.Errorf("Level(%v, %q) = %q, want %q", c.ok, c.effect, got, c.want)
		}
	}
}

func TestReason(t *testing.T) {
	for raw, want := range map[string]string{
		`Get "http://127.0.0.1:1/": dial tcp 127.0.0.1:1: connectex: No connection could be made because the target machine actively refused it.`: "refused",
		"dial tcp 10.0.0.1:22: connect: connection refused":                                                           "refused",
		"Get \"https://x\": context deadline exceeded (Client.Timeout exceeded while awaiting headers)":              "timeout",
		"dial tcp 10.0.0.1:22: i/o timeout":                                                                           "timeout",
		"dial tcp: lookup nope.example: no such host":                                                                 "dns",
		"x509: certificate has expired or is not yet valid":                                                           "tls",
		"tls: failed to verify certificate":                                                                           "tls",
		"read tcp 1.2.3.4:5->6.7.8.9:443: connection reset by peer":                                                   "reset",
		"dial tcp 10.9.9.9:80: connect: network is unreachable":                                                       "unreachable",
		"unexpected status 503":                                                                                       "unexpected",
		"no greeting from the server: EOF":                                                                            "unexpected",
		"no A record":                                                                                                 "unexpected",
		"no answer from 8.8.8.8":                                                                                      "noreply",
		"container is exited":                                                                                         "container",
		"no such container":                                                                                           "container",
		"Docker checks are turned off on this agent":                                                                  "disabled",
		"something nobody has seen":                                                                                   "other",
		"": "",
	} {
		if got := Reason(raw); got != want {
			t.Errorf("Reason(%q) = %q, want %q", raw, got, want)
		}
	}
}
