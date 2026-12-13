package tracing

import (
	"context"
	"fmt"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.37.0"
)

// ExporterConfig configures the OTLP trace exporter and tracer provider.
type ExporterConfig struct {
	Endpoint    string
	ServiceName string
	Environment string
	SampleRatio float64
}

// NewProvider creates and installs a global OpenTelemetry tracer provider.
// The caller owns the returned provider and must call Shutdown during process
// shutdown so buffered spans are flushed.
func NewProvider(ctx context.Context, cfg ExporterConfig) (*sdktrace.TracerProvider, error) {
	if cfg.ServiceName == "" {
		cfg.ServiceName = "kegryn-server"
	}

	attributes := []attribute.KeyValue{
		semconv.ServiceNameKey.String(cfg.ServiceName),
	}

	if cfg.Environment != "" {
		attributes = append(attributes, attribute.String("deployment.environment.name", cfg.Environment))
	}

	res, err := resource.New(
		ctx,
		resource.WithAttributes(attributes...),
	)
	if err != nil {
		return nil, fmt.Errorf("create tracing resource: %w", err)
	}

	options := []sdktrace.TracerProviderOption{sdktrace.WithResource(res)}
	if cfg.Endpoint != "" {
		exporter, err := otlptracegrpc.New(ctx, otlptracegrpc.WithEndpointURL(cfg.Endpoint))
		if err != nil {
			return nil, fmt.Errorf("create OTLP trace exporter: %w", err)
		}
		sampler := sdktrace.ParentBased(sdktrace.TraceIDRatioBased(cfg.SampleRatio))
		options = append(options, sdktrace.WithBatcher(exporter), sdktrace.WithSampler(sampler))
	} else {
		// Retain trace IDs and propagation without recording spans locally.
		options = append(options, sdktrace.WithSampler(sdktrace.NeverSample()))
	}
	provider := sdktrace.NewTracerProvider(options...)
	otel.SetTracerProvider(provider)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	return provider, nil
}
