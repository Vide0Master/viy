package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Vide0Master/viy/internal/aggregator/db"
)

// The manager script gives the agent beside the aggregator its key without signing in.
func TestAddAgentPrintsTheLinesOfEnv(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	var out strings.Builder
	if err := addAgent(ctx, dir, "Local", &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(out.String(), "\n")
	if len(lines) != 3 || !strings.HasPrefix(lines[0], "VIY_TOKEN=viy_") || !strings.HasPrefix(lines[1], "VIY_FINGERPRINT=sha256:") {
		t.Fatalf("%q", out.String())
	}
	database, err := db.Open(filepath.Join(dir, "viy.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	name, ok, err := database.LookupToken(ctx, strings.TrimPrefix(lines[0], "VIY_TOKEN="))
	if err != nil || !ok || name != "Local" {
		t.Fatal(name, ok, err)
	}
	if err := addAgent(ctx, dir, "local", &out); err == nil {
		t.Fatal("a second agent of the same name was accepted")
	}
}
