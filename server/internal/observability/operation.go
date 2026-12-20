package observability

import (
	"context"
	"errors"
	"strings"

	"github.com/kegryn/kegryn/server/internal/observability/metrics"
	"github.com/kegryn/kegryn/server/internal/observability/tracing"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// Begin accepts fixed operation names only. Errors are classified without
// recording their text, which may contain credentials or customer data.
func Begin(
	ctx context.Context,
	component, operation string,
	kind trace.SpanKind,
) (context.Context, func(error)) {
	return begin(ctx, component, operation, kind, nil)
}

// BeginDecision separates expected rejections from operational failures.
func BeginDecision(
	ctx context.Context,
	component, operation string,
	denied error,
) (context.Context, func(error)) {
	return begin(ctx, component, operation, trace.SpanKindInternal, denied)
}

func begin(
	ctx context.Context,
	component, operation string,
	kind trace.SpanKind,
	denied error,
) (context.Context, func(error)) {
	finish := metrics.StartOperation(ctx, component, operation)
	ctx, span := tracing.New("").
		Start(ctx, component+"."+strings.TrimPrefix(operation, "/"), trace.WithSpanKind(kind))
	return ctx, func(err error) {
		outcome := "success"
		switch {
		case errors.Is(err, context.Canceled):
			outcome = "canceled"
		case errors.Is(err, context.DeadlineExceeded):
			outcome = "timeout"
		case denied != nil && errors.Is(err, denied):
			outcome = "denied"
		case err != nil:
			outcome = "error"
		}
		span.SetAttributes(attribute.String("kegryn.outcome", outcome))
		if err != nil && outcome != "denied" {
			span.SetStatus(codes.Error, outcome)
		}
		finish(outcome)
		span.End()
	}
}

func StartJob(ctx context.Context, name string) (context.Context, func(error)) {
	return Begin(ctx, "worker", name, trace.SpanKindInternal)
}
