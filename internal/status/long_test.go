package status

import (
	"strings"
	"testing"
)

func TestAnEndlessListOfCodesIsRefused(t *testing.T) {
	if _, err := ParseCodes(strings.Repeat("200,", 1000) + "200"); err == nil {
		t.Fatal("taken")
	}
}
