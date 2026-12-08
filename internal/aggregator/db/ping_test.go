package db

import "testing"

func TestPingTarget(t *testing.T) {
	for _, good := range []string{"example.com", "10.0.0.1", "2001:db8::1"} {
		if field := checkTarget(&Check{Type: "ping", Target: good}); field != "" {
			t.Error(good, field)
		}
	}
	for _, bad := range []string{"", "example.com:80", "http://example.com", "a b"} {
		if checkTarget(&Check{Type: "ping", Target: bad}) != "target" {
			t.Error(bad)
		}
	}
}
