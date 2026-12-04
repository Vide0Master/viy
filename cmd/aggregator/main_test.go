package main

import "testing"

func TestParseAgents(t *testing.T) {
	got, err := parseAgents([]string{"a=0123456789abcdef", "b=fedcba9876543210"})
	if err != nil || got["0123456789abcdef"] != "a" || got["fedcba9876543210"] != "b" {
		t.Fatalf("%v %v", got, err)
	}
	for name, list := range map[string][]string{
		"no agents":       nil,
		"no separator":    {"a"},
		"no name":         {"=0123456789abcdef"},
		"short token":     {"a=0123456789abcde"},
		"duplicate token": {"a=0123456789abcdef", "b=0123456789abcdef"},
		"duplicate name":  {"a=0123456789abcdef", "a=fedcba9876543210"},
	} {
		if _, err := parseAgents(list); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
