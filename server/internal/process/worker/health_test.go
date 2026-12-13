package worker

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kegryn/kegryn/server/internal/observability/metrics"
)

func TestWorkerMetricsIndependentOfReadiness(t *testing.T) {
	handler := workerReadinessHandler(func(context.Context) error { return errors.New("offline") }, metrics.New())
	for path, code := range map[string]int{"/metrics": 200, "/readyz": 503} {
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, httptest.NewRequest("GET", path, nil))
		if res.Code != code {
			t.Errorf("%s: got %d", path, res.Code)
		}
		if path == "/metrics" && !strings.Contains(res.Body.String(), "kegryn_process_uptime_seconds") {
			t.Error("missing worker uptime")
		}
	}
}
