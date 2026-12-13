package logging

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"go.opentelemetry.io/otel/trace"
)

func TestRedactionAndCorrelation(t *testing.T) {
	var out bytes.Buffer
	log := newJSON(&out, slog.LevelWarn).With("api_key", "secret-value")
	sc := trace.NewSpanContext(trace.SpanContextConfig{TraceID: trace.TraceID{1}, SpanID: trace.SpanID{2}})
	ctx := trace.ContextWithSpanContext(t.Context(), sc)
	log.Info(ctx, "ignored")
	log.Warn(ctx, "accepted", slog.Group("headers", "Authorization", "secret-value"), "access_token", "secret-value")
	line := out.String()
	if strings.Contains(line, "secret-value") || strings.Contains(line, "ignored") || !strings.Contains(line, "accepted") || !strings.Contains(line, sc.TraceID().String()) || !strings.Contains(line, sc.SpanID().String()) {
		t.Fatal(line)
	}
}
