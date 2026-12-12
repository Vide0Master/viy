// Package checklog words what a check run was: how serious, and why it failed.
package checklog

import (
	"strings"

	"github.com/Vide0Master/viy/internal/status"
)

// Entry is one run of a check as the log tells it. Reason is a key the page words
// in each language; Error stays the raw text for whoever needs the detail.
type Entry struct {
	At     int64  `json:"at"` // unix milliseconds
	Level  string `json:"level"`
	Ms     int64  `json:"ms"`
	Code   int    `json:"code,omitempty"`
	Reason string `json:"reason,omitempty"`
	Error  string `json:"error,omitempty"`
}

// Level is "error" for a run that failed or left an outage, "warn" for one that
// passed while its status is worse than normal, "ok" otherwise.
func Level(ok bool, effect status.Effect) string {
	switch {
	case !ok || effect == status.Outage:
		return "error"
	case effect == status.Degraded:
		return "warn"
	}
	return "ok"
}

// rules are tried in order; the wording differs by system, the key does not.
var rules = []struct {
	key   string
	marks []string
}{
	{"container", []string{"container is", "no such container"}},
	{"disabled", []string{"turned off", "cannot run", "cannot look up", "not allowed"}},
	{"refused", []string{"refused"}},
	{"timeout", []string{"timeout", "timed out", "deadline exceeded"}},
	{"dns", []string{"no such host", "server misbehaving", "lookup "}},
	{"tls", []string{"x509", "tls:", "certificate"}},
	{"reset", []string{"reset by peer", "broken pipe"}},
	{"unreachable", []string{"unreachable", "no route to host"}},
	{"noreply", []string{"no answer from"}},
	{"unexpected", []string{"unexpected", "no greeting", "no a record", "no aaaa record", " record", "got "}},
}

// Reason names why a run failed from the error text an agent sent; "" for none.
func Reason(raw string) string {
	if raw == "" {
		return ""
	}
	text := strings.ToLower(raw)
	for _, r := range rules {
		for _, m := range r.marks {
			if strings.Contains(text, m) {
				return r.key
			}
		}
	}
	return "other"
}
