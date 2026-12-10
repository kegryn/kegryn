package middleware

import (
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	valkeyintegration "github.com/kegryn/kegryn/server/internal/integrations/valkey"
	"github.com/kegryn/kegryn/server/internal/security/authn"
	"github.com/kegryn/kegryn/server/pkg/apperror"
	"github.com/kegryn/kegryn/server/pkg/httputil"
)

type RateLimitMiddleware struct {
	store *valkeyintegration.Client
}

func NewRateLimitMiddleware(store *valkeyintegration.Client) (*RateLimitMiddleware, error) {
	if store == nil {
		return nil, fmt.Errorf("rate limit Valkey client is required")
	}
	return &RateLimitMiddleware{store: store}, nil
}

func (m *RateLimitMiddleware) Handle(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			m.handle(next, "read", 1200, 600).ServeHTTP(w, r)
			return
		}
		m.handle(next, "write", 600, 300).ServeHTTP(w, r)
	})
}

func (m *RateLimitMiddleware) handle(next http.Handler, class string, organizationLimit, credentialLimit int64) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		organizationID, ok := OrganizationIDFromContext(r.Context())
		if !ok {
			httputil.Error(w, apperror.NewUnauthorized("organization context required"))
			return
		}
		principal, ok := authn.PrincipalFromContext(r.Context())
		if !ok || principal.Credential.ID == uuid.Nil {
			httputil.Error(w, apperror.NewUnauthorized("authentication required"))
			return
		}
		organizationBudget, err := m.store.ConsumeFixedWindow(r.Context(), "http:organization:"+organizationID.String()+":"+class, organizationLimit, time.Minute)
		if err != nil {
			httputil.Error(w, apperror.NewServiceUnavailable("rate limit service unavailable", err))
			return
		}
		if !organizationBudget.Allowed {
			writeRateLimitResponse(w, organizationBudget, "organization rate limit exceeded")
			return
		}
		credentialBudget, err := m.store.ConsumeFixedWindow(r.Context(), "http:organization:"+organizationID.String()+":credential:"+principal.Credential.ID.String()+":"+class, credentialLimit, time.Minute)
		if err != nil {
			httputil.Error(w, apperror.NewServiceUnavailable("rate limit service unavailable", err))
			return
		}
		if !credentialBudget.Allowed {
			writeRateLimitResponse(w, credentialBudget, "credential rate limit exceeded")
			return
		}
		if float64(credentialBudget.Remaining)/float64(credentialBudget.Limit) < float64(organizationBudget.Remaining)/float64(organizationBudget.Limit) {
			writeRateLimitHeaders(w, credentialBudget)
		} else {
			writeRateLimitHeaders(w, organizationBudget)
		}
		next.ServeHTTP(w, r)
	})
}

func writeRateLimitResponse(w http.ResponseWriter, limit valkeyintegration.FixedWindowDecision, message string) {
	writeRateLimitHeaders(w, limit)
	retryAfter := int64(time.Until(limit.ResetAt).Seconds())
	if retryAfter < 1 {
		retryAfter = 1
	}
	w.Header().Set("Retry-After", strconv.FormatInt(retryAfter, 10))
	httputil.Error(w, apperror.NewTooManyRequests(message))
}

func writeRateLimitHeaders(w http.ResponseWriter, limit valkeyintegration.FixedWindowDecision) {
	w.Header().Set("X-RateLimit-Limit", strconv.FormatInt(limit.Limit, 10))
	w.Header().Set("X-RateLimit-Remaining", strconv.FormatInt(limit.Remaining, 10))
	w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(limit.ResetAt.Unix(), 10))
}

func (m *RateLimitMiddleware) HandleAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/v1/auth/") {
			next.ServeHTTP(w, r)
			return
		}
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			host = r.RemoteAddr
		}
		budget, err := m.store.ConsumeFixedWindow(r.Context(), "http:auth:peer:"+host, 30, time.Minute)
		if err != nil {
			httputil.Error(w, apperror.NewServiceUnavailable("rate limit service unavailable", err))
			return
		}
		if !budget.Allowed {
			writeRateLimitResponse(w, budget, "authentication rate limit exceeded")
			return
		}
		next.ServeHTTP(w, r)
	})
}
