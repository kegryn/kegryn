package observability

import (
	"context"
	"errors"
	"strings"

	"github.com/kegryn/kegryn/server/internal/observability/metrics"
	"github.com/kegryn/kegryn/server/internal/observability/tracing"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// Begin accepts fixed operation names only. Errors are classified without
// recording their text, which may contain credentials or customer data.
func Begin(ctx context.Context, component, operation string, kind trace.SpanKind) (context.Context, func(error)) {
	finish := metrics.StartOperation(ctx, component, operation)
	ctx, span := tracing.New("").Start(ctx, component+"."+strings.TrimPrefix(operation, "/"), trace.WithSpanKind(kind))
	return ctx, func(err error) {
		outcome := "success"
		switch {
		case errors.Is(err, context.Canceled):
			outcome = "canceled"
		case errors.Is(err, context.DeadlineExceeded):
			outcome = "timeout"
		case err != nil:
			outcome = "error"
		}
		if err != nil {
			span.SetStatus(codes.Error, outcome)
		}
		finish(outcome)
		span.End()
	}
}

func StartJob(ctx context.Context, name string) (context.Context, func(error)) {
	return Begin(ctx, "worker", name, trace.SpanKindInternal)
}
