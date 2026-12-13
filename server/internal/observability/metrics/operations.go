package metrics

import (
	"context"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

type registryKey struct{}

// WithRegistry carries the process-local instruments across request and job boundaries.
func WithRegistry(ctx context.Context, r *Registry) context.Context {
	return context.WithValue(ctx, registryKey{}, r)
}

type instruments struct {
	transitions  *prometheus.CounterVec
	answer       prometheus.Histogram
	talk         prometheus.Histogram
	deliveries   *prometheus.CounterVec
	rpc          *prometheus.CounterVec
	duration     *prometheus.HistogramVec
	active       *prometheus.GaugeVec
	httpDuration *prometheus.HistogramVec
	httpActive   prometheus.Gauge
}

func (r *Registry) registerOperations() {
	r.duration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "kegryn_operation_duration_seconds",
		Help:    "Completed operations by subsystem, bounded operation and outcome.",
		Buckets: []float64{.0001, .0005, .001, .005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10, 30, 60},
	}, []string{"component_type", "operation", "outcome"})
	r.active = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "kegryn_operations_in_flight",
		Help: "Operations currently running.",
	}, []string{"component_type", "operation"})
	r.httpDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name: "kegryn_http_request_duration_seconds",
		Help: "HTTP request duration by method, route pattern and status.",
	}, []string{"method", "route", "status"})
	r.httpActive = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "kegryn_http_requests_in_flight",
		Help: "HTTP requests currently being handled.",
	})
	r.deliveries = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "kegryn_delivery_attempts_total",
		Help: "Delivery attempts by channel and disposition.",
	}, []string{"channel", "outcome"})
	r.rpc = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "kegryn_grpc_requests_total",
		Help: "Unary RPCs by direction, method and gRPC status.",
	}, []string{"direction", "method", "code"})
	r.transitions = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "kegryn_call_transitions_total",
		Help: "Committed call lifecycle transitions.",
	}, []string{"event"})
	r.answer = prometheus.NewHistogram(prometheus.HistogramOpts{
		Name:    "kegryn_call_time_to_answer_seconds",
		Help:    "Time from call creation to answer.",
		Buckets: []float64{.1, .25, .5, 1, 2, 5, 10, 20, 30, 60, 120},
	})
	r.talk = prometheus.NewHistogram(prometheus.HistogramOpts{
		Name:    "kegryn_call_connected_seconds",
		Help:    "Time from answer to termination for answered calls, including hold time.",
		Buckets: []float64{1, 5, 15, 30, 60, 120, 300, 600, 1200, 1800, 3600, 7200},
	})
	r.MustRegister(
		r.transitions, r.answer, r.talk,
		r.deliveries, r.rpc, r.duration, r.active,
		r.httpDuration, r.httpActive,
	)
}

// CallTransition accepts only fixed outbox event names.
func CallTransition(ctx context.Context, event string, created, answered, ended time.Time) {
	r, _ := ctx.Value(registryKey{}).(*Registry)
	if r == nil {
		return
	}
	r.transitions.WithLabelValues(event).Inc()
	if answered.IsZero() {
		return
	}
	switch event {
	case "call.answered":
		if !created.IsZero() && !answered.Before(created) {
			r.answer.Observe(answered.Sub(created).Seconds())
		}
	case "call.completed", "call.failed", "call.cancelled":
		if !ended.Before(answered) {
			r.talk.Observe(ended.Sub(answered).Seconds())
		}
	}
}

func StartOperation(ctx context.Context, component, operation string) func(string) {
	r, _ := ctx.Value(registryKey{}).(*Registry)
	if r == nil {
		return func(string) {}
	}
	active := r.active.WithLabelValues(component, operation)
	active.Inc()
	start := time.Now()
	return func(outcome string) {
		active.Dec()
		r.duration.WithLabelValues(component, operation, outcome).Observe(time.Since(start).Seconds())
	}
}

func (r *Registry) StartHTTP() func(string, string, string) {
	r.httpActive.Inc()
	start := time.Now()
	return func(method, route, status string) {
		r.httpActive.Dec()
		r.httpDuration.WithLabelValues(method, route, status).Observe(time.Since(start).Seconds())
	}
}

func RecordDelivery(ctx context.Context, channel, outcome string) {
	if r, _ := ctx.Value(registryKey{}).(*Registry); r != nil {
		r.deliveries.WithLabelValues(channel, outcome).Inc()
	}
}

func RecordRPC(ctx context.Context, direction, method, code string) {
	if r, _ := ctx.Value(registryKey{}).(*Registry); r != nil {
		r.rpc.WithLabelValues(direction, method, code).Inc()
	}
}
