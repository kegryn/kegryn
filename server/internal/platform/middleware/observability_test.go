package middleware

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/observability/logging"
	"github.com/kegryn/kegryn/server/internal/observability/metrics"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestHTTPObservability(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	defer provider.Shutdown(t.Context())
	defer otel.SetTracerProvider(otel.GetTracerProvider())
	defer otel.SetTextMapPropagator(otel.GetTextMapPropagator())
	otel.SetTracerProvider(provider)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	var out bytes.Buffer
	logger := logging.NewWithHandler(slog.NewJSONHandler(&out, nil))
	registry := metrics.New()
	router := chi.NewRouter()
	router.Use(Tracing(), Request(), Logging(logger), Metrics(registry), Recovery)
	router.Get("/invite/{id}", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("token") != "private" {
			t.Error("request changed")
		}
		panic("private")
	})
	const traceID = "4bf92f3577b34da6a3ce929d0e0e4736"
	req := httptest.NewRequest("GET", "/invite/private?token=private", nil)
	req.Header.Set("traceparent", "00-"+traceID+"-00f067aa0ba902b7-01")
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)
	if res.Code != 500 || registry.Errors() != 1 || registry.Requests() != 1 {
		t.Fatalf("status %d errors %d", res.Code, registry.Errors())
	}
	spans := recorder.Ended()
	if len(spans) != 1 || spans[0].Name() != "GET /invite/{id}" || spans[0].Status().Code != codes.Error {
		t.Fatal("expected failed route span")
	}
	line := out.String()
	if strings.Contains(line, "private") {
		t.Fatal("raw request data logged")
	}
	for _, v := range []string{traceID, spans[0].SpanContext().SpanID().String(), res.Header().Get("X-Request-ID"), "/invite/{id}"} {
		if v == "" || !strings.Contains(line, v) {
			t.Fatalf("missing correlation %q", v)
		}
	}
}
