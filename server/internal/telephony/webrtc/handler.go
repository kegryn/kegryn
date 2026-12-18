package webrtc

import (
	"errors"
	"net/http"

	"github.com/kegryn/kegryn/server/internal/billing/admission"
	"github.com/kegryn/kegryn/server/internal/platform/middleware"
	"github.com/kegryn/kegryn/server/pkg/apperror"
	"github.com/kegryn/kegryn/server/pkg/httputil"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	if service == nil {
		panic("webrtc: service is required")
	}
	return &Handler{service: service}
}

func (h *Handler) IssueICECredentials(w http.ResponseWriter, r *http.Request) {
	organizationID, ok := middleware.OrganizationIDFromContext(r.Context())
	if !ok {
		httputil.Error(w, apperror.NewBadRequest("organization context required"))
		return
	}

	credentials, err := h.service.Issue(r.Context(), organizationID)
	if err != nil {
		if admission.TrafficDenied(err) {
			httputil.Error(w, apperror.NewForbidden("traffic limit reached"))
			return
		}
		if errors.Is(err, ErrIssueRateLimited) {
			httputil.Error(w, apperror.NewTooManyRequests("TURN credential issuance rate limit exceeded"))
			return
		}
		httputil.Error(w, apperror.NewInternal("issue TURN credentials", err))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	httputil.OK(w, credentials)
}
