package db

import (
	"strings"
	"testing"
)

// The script of a film pasted into a field must not be taken.
func TestEndlessValuesAreRefused(t *testing.T) {
	long := strings.Repeat("a", 3000)
	for name, c := range map[string]Check{
		"http":     {Type: "http", Target: "https://example.com/" + long},
		"tcp":      {Type: "tcp", Target: long + ":80"},
		"tls":      {Type: "tls", Target: long + ":443"},
		"resolver": {Type: "dns", Target: "example.com", Record: "A", Resolver: long},
		"port":     {Type: "dns", Target: "example.com", Record: "A", Resolver: long + ":53"},
	} {
		if checkTarget(&c) == "" {
			t.Error(name, "was taken")
		}
	}
}
