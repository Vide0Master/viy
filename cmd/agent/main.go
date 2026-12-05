// Command agent sends data about this machine to a Viy aggregator.
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/Vide0Master/viy/internal/agent/config"
	"github.com/Vide0Master/viy/internal/agent/host"
	"github.com/Vide0Master/viy/internal/agent/link"
)

func main() {
	path := flag.String("config", defaultConfig(), "path to the YAML config")
	flag.Parse()

	cfg, err := config.Load(*path)
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := link.Run(ctx, cfg, host.Collect); err != nil && !errors.Is(err, context.Canceled) {
		log.Fatal(err)
	}
}

// defaultConfig is viy-agent.yaml next to the executable.
func defaultConfig() string {
	exe, err := os.Executable()
	if err != nil {
		return "viy-agent.yaml"
	}
	return filepath.Join(filepath.Dir(exe), "viy-agent.yaml")
}
