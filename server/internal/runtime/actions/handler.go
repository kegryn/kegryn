package actions

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/platform/middleware"
	"github.com/kegryn/kegryn/server/internal/security/authn"
	"github.com/kegryn/kegryn/server/pkg/apperror"
	"github.com/kegryn/kegryn/server/pkg/httputil"
)

type Handler struct{ service *Service }

func (h *Handler) scope(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, bool) {
	w.Header().Set("Cache-Control", "no-store")
	org, ok := middleware.OrganizationIDFromContext(r.Context())
	_, human := authn.UserIDFromContext(r.Context())
	if !ok || !human || org == uuid.Nil {
		httputil.Error(w, apperror.NewForbidden("user and organization required"))
		return uuid.Nil, uuid.Nil, false
	}
	if !h.service.available(r.Context(), org) {
		httputil.Error(w, apperror.NewForbidden("action data unavailable in this region"))
		return uuid.Nil, uuid.Nil, false
	}
	var id uuid.UUID
	if raw := chi.URLParam(r, "id"); raw != "" {
		var err error
		id, err = uuid.Parse(raw)
		if err != nil || id == uuid.Nil {
			httputil.Error(w, apperror.NewBadRequest("invalid identifier"))
			return uuid.Nil, uuid.Nil, false
		}
	}
	return org, id, true
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(new(any)) != io.EOF {
		httputil.Error(w, apperror.NewBadRequest("invalid action request"))
		return false
	}
	return true
}

func failed(w http.ResponseWriter, err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, denied) || errors.Is(err, pgx.ErrNoRows) {
		httputil.Error(w, apperror.NewConflict("action unavailable or decision already final"))
	} else {
		httputil.Error(w, apperror.NewInternal("action service", err))
	}
	return true
}

func (h *Handler) permissions(w http.ResponseWriter, r *http.Request) {
	org, agent, ok := h.scope(w, r)
	if !ok {
		return
	}
	if r.Method == http.MethodPut {
		var req permissionInput
		if !decode(w, r, &req) {
			return
		}
		actor, _ := authn.UserIDFromContext(r.Context())
		if !failed(w, h.service.Set(r.Context(), org, agent, actor, chi.URLParam(r, "name"), req.Mode)) {
			w.WriteHeader(http.StatusNoContent)
		}
		return
	}
	list, err := h.service.Permissions(r.Context(), org, agent)
	if failed(w, err) {
		return
	}
	httputil.OK(w, list)
}

func (h *Handler) simulate(w http.ResponseWriter, r *http.Request) {
	org, id, ok := h.scope(w, r)
	if !ok {
		return
	}
	mode, err := h.service.Simulate(r.Context(), org, id, chi.URLParam(r, "name"))
	if !failed(w, err) {
		httputil.OK(w, map[string]string{"decision": mode})
	}
}

func (h *Handler) decide(w http.ResponseWriter, r *http.Request) {
	org, id, ok := h.scope(w, r)
	if !ok {
		return
	}
	var req decisionInput
	if !decode(w, r, &req) {
		return
	}
	if req.Approved == nil {
		httputil.Error(w, apperror.NewBadRequest("approved required"))
		return
	}
	actor, _ := authn.UserIDFromContext(r.Context())
	if !failed(w, h.service.Decide(r.Context(), org, id, actor, *req.Approved)) {
		w.WriteHeader(http.StatusNoContent)
	}
}

func (h *Handler) pending(w http.ResponseWriter, r *http.Request) {
	org, _, ok := h.scope(w, r)
	if !ok {
		return
	}
	items, err := h.service.Pending(r.Context(), org)
	if !failed(w, err) {
		httputil.OK(w, items)
	}
}

func (h *Handler) report(w http.ResponseWriter, r *http.Request) {
	org, call, ok := h.scope(w, r)
	if !ok {
		return
	}
	var after int64
	if raw := r.URL.Query().Get("after"); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n < 0 {
			httputil.Error(w, apperror.NewBadRequest("invalid cursor"))
			return
		}
		after = n
	}
	items, err := h.service.Report(r.Context(), org, call, after, strings.HasSuffix(r.URL.Path, "/receipts"))
	if failed(w, err) {
		return
	}
	if call != uuid.Nil {
		httputil.OK(w, items)
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Content-Disposition", `attachment; filename="actions.ndjson"`)
	encoder := json.NewEncoder(w)
	for _, event := range items {
		if encoder.Encode(event) != nil {
			return
		}
	}
}
