package metrics

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
)

type unavailableStore struct{ sharedStore }

func (unavailableStore) TelecomMetrics(context.Context) (map[string]string, map[string]string, error) {
	return nil, nil, errors.New("offline")
}

func TestProcessMetricsSurviveStoreFailure(t *testing.T) {
	registry := New(unavailableStore{})
	registry.IncRequests()
	res := httptest.NewRecorder()
	Handler(registry).ServeHTTP(res, httptest.NewRequest("GET", "/metrics", nil))
	for _, sample := range []string{"kegryn_http_requests_total 1", "kegryn_telecom_scrape_success 0", "go_goroutines ", "kegryn_process_uptime_seconds "} {
		if !strings.Contains(res.Body.String(), sample) {
			t.Errorf("missing %s", sample)
		}
	}
}
