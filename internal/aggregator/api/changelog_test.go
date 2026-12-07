package api

import (
	"strings"
	"testing"
)

func TestChangelogNeedsSession(t *testing.T) {
	e := setup(t)
	e.expect(t, "GET", "/api/changelog", "", 401, `"unauthorized"`)
	e.register(t)
	e.expect(t, "GET", "/api/changelog", "", 200, `{"text":"# Changelog\n"}`)
}

// The admin's browser asks GitHub about newer commits; nothing else outside is allowed.
func TestPageMayAskGitHubOnly(t *testing.T) {
	res, _ := setup(t).do(t, "GET", "/admin", "")
	want := "default-src 'self'; img-src 'self' blob:; connect-src 'self' https://api.github.com; frame-ancestors 'none'"
	if got := res.Header.Get("Content-Security-Policy"); strings.TrimSpace(got) != want {
		t.Fatal(got)
	}
}
