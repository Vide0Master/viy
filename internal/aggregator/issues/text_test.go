package issues

import (
	"strings"
	"testing"
)

func TestEveryKindHasWords(t *testing.T) {
	kinds := []string{"agentOffline", "agentBlocked", "agentAddress", "agentSettings", "disk", "memory", "cpu", "agentVersion", "mail", "push", "telegram", "backup"}
	for language, w := range words {
		for _, k := range append(kinds, "opened", "closed") {
			if w[k] == "" {
				t.Error(language, k)
			}
		}
		for _, k := range kinds {
			got := Text(language, nil, []Issue{{Kind: k, Subject: "a", Detail: "d"}})
			if strings.Contains(got, "{") {
				t.Error(got)
			}
		}
	}
	got := Text("en", []Issue{{Kind: "disk", Subject: "ps", Detail: "93%"}}, []Issue{{Kind: "mail", Detail: "timeout"}})
	if want := "⚠️ Viy: something is wrong\n• ps: the system disk is 93% full\n✅ Viy: no longer wrong\n• Mail is not leaving"; got != want {
		t.Error(got)
	}
}
