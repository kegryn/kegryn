package worker

import (
	"context"
	"log/slog"
	"fmt"

	"github.com/kegryn/kegryn/server/internal/observability/logging"
	"github.com/kegryn/kegryn/server/internal/platform/config"
)

func Run(ctx context.Context) error {
	logger := logging.New().With(slog.String("process", "worker"))

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}

	if err := cfg.ValidateForWorker(); err != nil {
		return fmt.Errorf("validate configuration: %w", err)
	}

	modules, err := newModules(ctx, cfg)
	if err != nil {
		return err
	}
	defer modules.close(logger)

	if err := modules.ready(ctx); err != nil {
		return fmt.Errorf("worker readiness: %w", err)
	}

	if err := runWorkloadsWithReadiness(ctx, logger, modules); err != nil {
		return fmt.Errorf("worker runtime: %w", err)
	}

	logger.Info(context.Background(), "worker stopped")
	return nil
}
