package entitlements

import (
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/pkg/httputil"
)

// Get reports eligibility. Provisioning and user permissions remain separate.
func (s *Service) Get(w http.ResponseWriter, r *http.Request, org uuid.UUID) {
	view, ok := s.CurrentView(w, r, org)
	if ok {
		httputil.OK(w, view)
	}
}

// CurrentView writes the HTTP error if the effective plan is unavailable.
func (s *Service) CurrentView(
	w http.ResponseWriter,
	r *http.Request,
	org uuid.UUID,
) (plans.Entitlements, bool) {
	plan, err := s.Resolve(r.Context(), org, time.Now())
	if errors.Is(err, ErrDenied) {
		w.WriteHeader(http.StatusForbidden)
		return plans.Entitlements{}, false
	}
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return plans.Entitlements{}, false
	}
	return plans.View(plan), true
}
