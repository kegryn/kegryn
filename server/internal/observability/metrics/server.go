package metrics

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/common/expfmt"
)

func Handler(registry *Registry) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		counters, gauges, err := registry.Snapshot(ctx)
		// Keep process metrics available during a Valkey outage.
		available := 1
		if err != nil {
			available = 0
		}
		families, err := registry.Gather()
		if err != nil {
			http.Error(w, "metrics unavailable", http.StatusServiceUnavailable)
			return
		}
		for _, family := range families {
			if _, err := expfmt.MetricFamilyToText(w, family); err != nil {
				return
			}
		}
		if registry.store == nil {
			return
		}
		_, _ = fmt.Fprintf(
			w,
			"# TYPE kegryn_telecom_scrape_success gauge\nkegryn_telecom_scrape_success %d\n",
			available,
		)
		if available == 0 {
			return
		}
		writeTelecom(w, counters, "counter")
		writeTelecom(w, gauges, "gauge")
	})
}

func writeTelecom(w http.ResponseWriter, values map[string]string, metricType string) {
	fields := make([]string, 0, len(values))
	for field := range values {
		fields = append(fields, field)
	}
	sort.Strings(fields)
	declared := make(map[string]struct{})
	for _, field := range fields {
		name, labels, err := ParseSeries(field)
		if err != nil {
			continue
		}
		value := values[field]
		if _, err := strconv.ParseFloat(value, 64); err != nil {
			continue
		}
		if _, ok := declared[name]; !ok {
			_, _ = fmt.Fprintf(w, "# TYPE kegryn_%s %s\n", name, metricType)
			declared[name] = struct{}{}
		}
		_, _ = fmt.Fprintf(w, "kegryn_%s%s %s\n", name, prometheusLabels(labels), value)
	}
}

func prometheusLabels(labels [3]string) string {
	names := [3]string{"trunk_id", "endpoint_id", "result"}
	items := make([]string, 0, 3)
	for index, value := range labels {
		if value != "" {
			items = append(items, names[index]+`="`+strings.ReplaceAll(value, `"`, `\"`)+`"`)
		}
	}
	if len(items) == 0 {
		return ""
	}
	return "{" + strings.Join(items, ",") + "}"
}
