package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/kegryn/kegryn/server/internal/observability/logging"
	processworker "github.com/kegryn/kegryn/server/internal/process/worker"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := processworker.Run(ctx); err != nil {
		logging.New().Error(context.Background(), "worker failed", "error", err)
		os.Exit(1)
	}
}
