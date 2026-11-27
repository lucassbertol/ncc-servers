// Command ncc-agent sends the metrics of this machine to the panel.
package main

import (
	"context"
	"errors"
	"log"
	"os"
	"os/signal"
	"syscall"

	"ncc/internal/agent"
	"ncc/internal/collect"
	"ncc/internal/proto"
)

func main() {
	log.SetFlags(0) // journald already timestamps
	cfg, err := agent.LoadConfig(os.Getenv)
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log.Printf("enviando métricas para %s", cfg.PanelURL)
	err = agent.Run(ctx, cfg, collect.New(cfg.PanelURL).Collect, proto.Interval, log.Printf)
	if err != nil && !errors.Is(err, context.Canceled) {
		log.Fatal(err)
	}
}
