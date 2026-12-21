package automation

import (
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
	"github.com/kegryn/kegryn/server/pkg/httputil"
)

func (s *Service) GetLimits(w http.ResponseWriter, r *http.Request, org uuid.UUID) {
	b, err := s.settings(r.Context(), org)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	httputil.OK(w, Limits{
		Daily:    b.DailyLimitMicros,
		Monthly:  b.UsageLimitMicros,
		Duration: b.MaxCallSeconds,
	})
}

func (s *Service) GetRecharge(w http.ResponseWriter, r *http.Request, org uuid.UUID) {
	b, err := s.settings(r.Context(), org)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	httputil.OK(w, RechargeSettings{
		AutoRecharge:  b.RechargeSubscriptionID != nil,
		Threshold:     b.ThresholdMicros,
		Amount:        b.RechargeMicros,
		RechargeLimit: b.RechargeLimitMicros,
	})
}

func (s *Service) PatchLimits(w http.ResponseWriter, r *http.Request, org uuid.UUID) {
	patch := httpapi.Decode[LimitsPatch](w, r, 4096)
	if patch == nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	writeResult(w, s.updateLimits(r.Context(), org, *patch))
}

func (s *Service) Update(w http.ResponseWriter, r *http.Request, org uuid.UUID) {
	settings := httpapi.Decode[RechargeSettings](w, r, 4096)
	if settings == nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	writeResult(w, s.configure(r.Context(), org, *settings))
}

func writeResult(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrSettings):
		w.WriteHeader(http.StatusBadRequest)
	case errors.Is(err, ErrSubscription):
		w.WriteHeader(http.StatusConflict)
	case err != nil:
		w.WriteHeader(http.StatusInternalServerError)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
