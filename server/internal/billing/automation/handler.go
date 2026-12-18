package automation

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/pkg/httputil"
)

func (s *Service) GetLimits(w http.ResponseWriter, r *http.Request, org uuid.UUID) {
	b, err := s.settings(r.Context(), org)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	httputil.OK(w, Limits{Daily: b.DailyLimitMicros, Monthly: b.UsageLimitMicros, Duration: b.MaxCallSeconds})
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
	var patch LimitsPatch
	if decode(w, r, &patch) {
		writeResult(w, s.updateLimits(r.Context(), org, patch))
	}
}

func (s *Service) Update(w http.ResponseWriter, r *http.Request, org uuid.UUID) {
	var settings RechargeSettings
	if decode(w, r, &settings) {
		writeResult(w, s.configure(r.Context(), org, settings, LimitsPatch{}))
	}
}

// UpdateLegacy preserves the combined organization wallet contract.
func (s *Service) UpdateLegacy(w http.ResponseWriter, r *http.Request, org uuid.UUID) {
	var req struct {
		RechargeSettings
		Duration *int32 `json:"max_call_seconds"`
		Daily    *int64 `json:"daily_limit_micros"`
		Monthly  *int64 `json:"usage_limit_micros"`
	}
	if decode(w, r, &req) {
		limits := LimitsPatch{Daily: req.Daily, Monthly: req.Monthly, Duration: req.Duration}
		writeResult(w, s.configure(r.Context(), org, req.RechargeSettings, limits))
	}
}

func decode[T any](w http.ResponseWriter, r *http.Request, req *T) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&req) != nil || req == nil || decoder.Decode(new(any)) != io.EOF {
		w.WriteHeader(http.StatusBadRequest)
		return false
	}
	return true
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
