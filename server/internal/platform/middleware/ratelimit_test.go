package middleware

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/ulule/limiter/v3/drivers/store/memory"
)

func TestAuthClientBudget(t *testing.T) {
	m, err := NewRateLimitMiddleware(memory.NewStore(), netip.MustParsePrefix("192.0.2.1/32"))
	if err != nil {
		t.Fatal(err)
	}
	h := m.HandleAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	request := func(peer, forwarded string) int {
		r := httptest.NewRequest("POST", "/v1/auth/flows", nil)
		r.RemoteAddr = peer + ":1234"
		r.Header.Set("X-Forwarded-For", forwarded)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	for range 30 {
		if request("192.0.2.1", "192.0.2.2") != 204 {
			t.Fatal("premature limit")
		}
	}
	if request("192.0.2.2", "192.0.2.3") != 429 {
		t.Fatal("untrusted forwarding bypassed limit")
	}
	if request("192.0.2.1", "192.0.2.3") != 204 {
		t.Fatal("distinct clients share proxy budget")
	}
}
