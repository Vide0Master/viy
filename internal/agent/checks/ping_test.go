package checks

import (
	"strings"
	"testing"

	viyv1 "github.com/Vide0Master/viy/gen/viy/v1"
)

func TestPing(t *testing.T) {
	r := Probe(t.Context(), &viyv1.CheckSpec{Type: "ping", Target: "127.0.0.1", TimeoutS: 2})
	// Without the right to send ICMP there is nothing to try, and the message says what to do.
	if !r.Ok && strings.Contains(r.Error, "not allowed") {
		t.Skip(r.Error)
	}
	if !r.Ok {
		t.Fatal(r.Error)
	}
	// An address that is reserved for documents answers nobody.
	if r := Probe(t.Context(), &viyv1.CheckSpec{Type: "ping", Target: "192.0.2.1", TimeoutS: 1}); r.Ok {
		t.Fatal("an answer from nowhere")
	}
}
