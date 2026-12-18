package middleware

import (
	"net/http"
	"strings"
	"time"

	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/kegryn/kegryn/server/internal/observability/logging"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// Use the matched route after routing. Raw paths and queries can contain credentials.
func Logging(logger *logging.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			log := logger.With("request_id", RequestID(r.Context()))
			ctx := logging.With(r.Context(), log)
			writer := chimw.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(writer, r.WithContext(ctx))
			status := writer.Status()
			if status == 0 {
				status = http.StatusOK
			}
			route := routePattern(r)
			method := requestMethod(r.Method)
			span := trace.SpanFromContext(ctx)
			span.SetName(method + " " + route)
			span.SetAttributes(
				attribute.String("http.request.method", method),
				attribute.String("http.route", route),
				attribute.Int("http.response.status_code", status),
			)
			write := log.Info
			if status >= 500 {
				span.SetStatus(codes.Error, "")
				write = log.Error
			}
			message := "http request"
			// Include rejections before route matching (CORS, browser and peer limits).
			// Do not persist attacker-controlled paths or force DB writes before rate limiting.
			if status >= 400 && (strings.HasPrefix(r.URL.Path, "/v1/auth/") ||
				strings.HasPrefix(r.URL.Path, "/v1/users/")) {
				message = "identity.authentication.failed"
			}
			write(ctx, message, "method", method, "route", route,
				"status", status, "duration_ms", time.Since(start).Milliseconds())
		})
	}
}
