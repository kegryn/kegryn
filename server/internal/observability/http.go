package observability

import (
	"errors"
	"net/http"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// Transport measures the round trip to response headers. Keep the caller's
// transport and outbound headers intact, including egress policy and signatures.
type Transport struct {
	Service string
	Base    http.RoundTripper
}

func (t Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	ctx, end := Begin(req.Context(), "http_client", t.Service, trace.SpanKindClient)
	res, err := t.Base.RoundTrip(req.WithContext(ctx))
	outcome := err
	if res != nil {
		trace.SpanFromContext(ctx).SetAttributes(attribute.Int("http.response.status_code", res.StatusCode))
		if res.StatusCode >= 400 {
			outcome = errors.New("upstream HTTP error")
		}
	}
	end(outcome)
	return res, err
}

func (t Transport) CloseIdleConnections() {
	if c, ok := t.Base.(interface{ CloseIdleConnections() }); ok {
		c.CloseIdleConnections()
	}
}
