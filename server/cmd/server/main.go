package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/kegryn/kegryn/server/internal/observability/logging"
	processserver "github.com/kegryn/kegryn/server/internal/process/server"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := processserver.Run(ctx); err != nil {
		logging.New().Error(context.Background(), "server failed", "error", err)
		os.Exit(1)
	}
}
