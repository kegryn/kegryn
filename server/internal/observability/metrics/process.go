package metrics

import (
	"runtime"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
)

// Each process owns its collectors. Domain packages can register instruments
// without sharing the global Prometheus registry.
func (r *Registry) registerProcess() {
	started := time.Now()
	r.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		prometheus.NewGaugeFunc(prometheus.GaugeOpts{
			Name: "kegryn_process_uptime_seconds",
			Help: "Process uptime in seconds.",
		}, func() float64 { return time.Since(started).Seconds() }),
		prometheus.NewGaugeFunc(prometheus.GaugeOpts{
			Name: "kegryn_process_goroutines",
			Help: "Current number of goroutines.",
		}, func() float64 { return float64(runtime.NumGoroutine()) }),
		prometheus.NewCounterFunc(prometheus.CounterOpts{
			Name: "kegryn_http_requests_total",
			Help: "HTTP requests recorded.",
		}, func() float64 { return float64(r.Requests()) }),
		prometheus.NewCounterFunc(prometheus.CounterOpts{
			Name: "kegryn_http_errors_total",
			Help: "HTTP server errors recorded.",
		}, func() float64 { return float64(r.Errors()) }),
	)
}
