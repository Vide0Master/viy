package updates

import (
	"strings"
	"testing"
)

// Only published builds carry it; a local one must still build and run.
func TestChangelogIsOptional(t *testing.T) {
	if text := Changelog(); text != "" && !strings.HasPrefix(text, "# Changelog") {
		t.Fatalf("%.80q", text)
	}
}
