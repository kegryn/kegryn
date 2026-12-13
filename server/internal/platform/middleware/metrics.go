package middleware

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/observability/metrics"
)

func requestMethod(method string) string {
	switch method {
	case "GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS", "CONNECT", "TRACE":
		return method
	default:
		return "OTHER"
	}
}

func routePattern(r *http.Request) string {
	if rc := chi.RouteContext(r.Context()); rc != nil {
		if route := rc.RoutePattern(); route != "" {
			return route
		}
	}
	return "unmatched"
}

func Metrics(registry *metrics.Registry) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			finish := registry.StartHTTP()
			registry.IncRequests()

			writer := &responseWriter{ResponseWriter: w}
			next.ServeHTTP(writer, r.WithContext(metrics.WithRegistry(r.Context(), registry)))
			if writer.status == 0 {
				writer.status = http.StatusOK
			}
			finish(requestMethod(r.Method), routePattern(r), strconv.Itoa(writer.status))

			if writer.status >= http.StatusInternalServerError {
				registry.IncErrors()
			}
		})
	}
}

type responseWriter struct {
	http.ResponseWriter
	status int
}

func (w *responseWriter) WriteHeader(status int) {
	if w.status != 0 {
		return
	}

	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *responseWriter) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}

	return w.ResponseWriter.Write(body)
}

// Unwrap lets http.ResponseController reach optional capabilities of the
// underlying ResponseWriter (for example Flush or Hijack).
func (w *responseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}
