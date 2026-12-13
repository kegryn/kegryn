package worker

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/kegryn/kegryn/server/internal/observability/logging"
	"github.com/kegryn/kegryn/server/internal/observability/metrics"
	"github.com/kegryn/kegryn/server/internal/observability/tracing"
	"go.opentelemetry.io/otel/codes"
)

func (m *modules) ready(ctx context.Context) (err error) {
	ctx, span := tracing.New("").Start(ctx, "worker.readiness")
	defer func() {
		if err != nil {
			span.SetStatus(codes.Error, "dependency unavailable")
		}
		span.End()
	}()
	if err := m.postgres.Ping(ctx); err != nil {
		return fmt.Errorf("postgres: %w", err)
	}
	if err := m.valkey.Ping(ctx); err != nil {
		return fmt.Errorf("valkey: %w", err)
	}
	if err := m.nats.Ping(ctx); err != nil {
		return fmt.Errorf("nats: %w", err)
	}
	return nil
}

func runWorkloadsWithReadiness(ctx context.Context, logger *logging.Logger, modules *modules) error {
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", ":8081")
	if err != nil {
		return fmt.Errorf("listen for worker readiness: %w", err)
	}

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	server := &http.Server{
		Handler:           workerReadinessHandler(modules.ready, modules.metrics),
		ReadHeaderTimeout: 5 * time.Second,
	}
	serverErr := make(chan error, 1)
	go func() {
		err := server.Serve(listener)
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		serverErr <- err
	}()

	workErr := make(chan error, 1)
	go func() {
		workErr <- runWorkloads(runCtx, logger, modules)
	}()

	var result error
	select {
	case <-ctx.Done():
	case err := <-workErr:
		result = err
		if err == nil && ctx.Err() == nil {
			result = fmt.Errorf("worker workloads exited unexpectedly")
		}
	case err := <-serverErr:
		result = err
		if err == nil && ctx.Err() == nil {
			result = fmt.Errorf("worker readiness server exited unexpectedly")
		}
	}

	cancel()
	shutdownCtx, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	if err := server.Shutdown(shutdownCtx); err != nil && result == nil {
		result = fmt.Errorf("shutdown worker readiness: %w", err)
	}
	return result
}

func workerReadinessHandler(ready func(context.Context) error, registry *metrics.Registry) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", metrics.Handler(registry))
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		registry.IncRequests()
		finish := registry.StartHTTP()
		status := "200"
		defer func() { finish(r.Method, "/readyz", status) }()
		ctx, cancel := context.WithTimeout(metrics.WithRegistry(r.Context(), registry), 2*time.Second)
		defer cancel()
		if err := ready(ctx); err != nil {
			status = "503"
			registry.IncErrors()
			http.Error(w, "worker dependencies unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ready\n"))
	})
	return mux
}
