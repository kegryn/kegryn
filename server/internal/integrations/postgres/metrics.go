package postgres

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/observability"
	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/otel/trace"
)

type queryTracer struct{}

type queryKey struct{}

// Record only the SQL verb, never statement text, parameters or server errors.
func (queryTracer) TraceQueryStart(
	ctx context.Context,
	_ *pgx.Conn,
	data pgx.TraceQueryStartData,
) context.Context {
	sql := strings.TrimSpace(data.SQL)
	if strings.HasPrefix(sql, "-- name:") {
		_, sql, _ = strings.Cut(sql, "\n")
	}
	verb, _, _ := strings.Cut(strings.TrimSpace(sql), " ")
	if i := strings.IndexAny(verb, "\n\t\r"); i >= 0 {
		verb = verb[:i]
	}
	verb = strings.ToUpper(verb)
	switch verb {
	case "SELECT", "INSERT", "UPDATE", "DELETE", "WITH", "BEGIN", "COMMIT", "ROLLBACK", "COPY":
	default:
		verb = "OTHER"
	}
	ctx, end := observability.Begin(ctx, "postgres", verb, trace.SpanKindClient)
	return context.WithValue(ctx, queryKey{}, end)
}

func (queryTracer) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryEndData) {
	if end, ok := ctx.Value(queryKey{}).(func(error)); ok {
		end(data.Err)
	}
}

func (c *Client) RegisterMetrics(registry *prometheus.Registry) {
	registry.MustRegister(
		prometheus.NewGaugeFunc(prometheus.GaugeOpts{
			Name: "kegryn_postgres_pool_acquired",
			Help: "Connections currently checked out.",
		}, func() float64 { return float64(c.pool.Stat().AcquiredConns()) }),
		prometheus.NewGaugeFunc(prometheus.GaugeOpts{
			Name: "kegryn_postgres_pool_max",
			Help: "Configured pool capacity.",
		}, func() float64 { return float64(c.pool.Stat().MaxConns()) }),
		prometheus.NewCounterFunc(prometheus.CounterOpts{
			Name: "kegryn_postgres_pool_empty_acquires_total",
			Help: "Successful acquisitions that waited for a connection.",
		}, func() float64 { return float64(c.pool.Stat().EmptyAcquireCount()) }),
	)
}
