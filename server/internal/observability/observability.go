package observability

import (
	"context"
	"time"

	"github.com/kegryn/kegryn/server/internal/observability/logging"
	"github.com/kegryn/kegryn/server/internal/observability/tracing"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

type Observability struct {
	Logger   *logging.Logger
	provider *sdktrace.TracerProvider
}

// Start installs the process provider before any handlers are constructed.
func Start(ctx context.Context, cfg Config, process, environment string) (*Observability, error) {
	level, err := cfg.validate()
	if err != nil {
		return nil, err
	}
	service := "kegryn-" + process
	logger := logging.NewAtLevel(level).
		With("service", service, "process", process, "environment", environment)
	provider, err := tracing.NewProvider(ctx, tracing.ExporterConfig{
		ServiceName: service,
		Environment: environment,
		Endpoint:    cfg.TraceEndpoint,
		SampleRatio: cfg.TraceSampleRatio,
	})
	if err != nil {
		return nil, err
	}
	logger.Info(
		ctx,
		"observability initialized",
		"trace_export",
		cfg.TraceEndpoint != "",
		"sample_ratio",
		cfg.TraceSampleRatio,
	)
	return &Observability{
		Logger:   logger,
		provider: provider,
	}, nil
}

// Shutdown runs after application workloads stop, independently of cancellation.
func (o *Observability) Shutdown() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := o.provider.Shutdown(ctx); err != nil {
		o.Logger.Warn(ctx, "trace shutdown failed", "error", err)
	}
}
