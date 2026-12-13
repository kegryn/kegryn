package logging

import (
	"context"
	"io"
	"log/slog"
	"os"

	"go.opentelemetry.io/otel/trace"
)

// Logger is Kegryn's application logging facade.
//
// Keep application code dependent on this type rather than constructing
// sloggers throughout the codebase. The implementation can evolve without
// changing callers.
type Logger struct {
	logger *slog.Logger
}

// New creates a logger that writes structured JSON logs to stdout.
func New() *Logger {
	return NewAtLevel(slog.LevelInfo)
}

func NewAtLevel(level slog.Level) *Logger {
	return newJSON(os.Stdout, level)
}

func newJSON(w io.Writer, level slog.Level) *Logger {
	return NewWithHandler(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level, ReplaceAttr: redact}))
}

type correlated struct{ slog.Handler }

func (h correlated) WithAttrs(attrs []slog.Attr) slog.Handler {
	return correlated{h.Handler.WithAttrs(attrs)}
}
func (h correlated) WithGroup(name string) slog.Handler { return correlated{h.Handler.WithGroup(name)} }
func (h correlated) Handle(ctx context.Context, r slog.Record) error {
	if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
		r.AddAttrs(slog.String("trace_id", sc.TraceID().String()), slog.String("span_id", sc.SpanID().String()))
	}
	return h.Handler.Handle(ctx, r)
}

// NewWithHandler creates a Logger backed by the supplied slog handler.
// It is primarily useful for tests and alternate output configuration.
func NewWithHandler(handler slog.Handler) *Logger {
	return &Logger{logger: slog.New(correlated{handler})}
}

// Slog returns the underlying slog logger for infrastructure integrations.
func (l *Logger) Slog() *slog.Logger {
	return l.logger
}

// With returns a logger with the supplied attributes attached to every entry.
func (l *Logger) With(args ...any) *Logger {
	return &Logger{logger: l.logger.With(args...)}
}

// Debug logs a debug-level message.
func (l *Logger) Debug(ctx context.Context, msg string, args ...any) {
	l.logger.DebugContext(ctx, msg, args...)
}

// Info logs an informational message.
func (l *Logger) Info(ctx context.Context, msg string, args ...any) {
	l.logger.InfoContext(ctx, msg, args...)
}

// Warn logs a warning-level message.
func (l *Logger) Warn(ctx context.Context, msg string, args ...any) {
	l.logger.WarnContext(ctx, msg, args...)
}

// Error logs an error-level message.
func (l *Logger) Error(ctx context.Context, msg string, args ...any) {
	l.logger.ErrorContext(ctx, msg, args...)
}
