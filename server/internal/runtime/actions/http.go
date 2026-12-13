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
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/platform/middleware"
	"github.com/kegryn/kegryn/server/internal/security/authn"
	"github.com/kegryn/kegryn/server/pkg/apperror"
	"github.com/kegryn/kegryn/server/pkg/httputil"
)

func (s *Service) Register(r chi.Router) {
	r.Get("/agents/{id}/actions", s.permissions)
	r.Put("/agents/{id}/actions/{name}", s.permissions)
	r.Get("/sessions/{id}/actions/{name}/simulate", s.simulate)
	r.Get("/actions/approvals", s.pending)
	r.Post("/actions/approvals/{id}", s.decide)
	r.Get("/calls/{id}/actions/timeline", s.report)
	r.Get("/calls/{id}/actions/receipts", s.report)
	r.Get("/actions/audit.ndjson", s.report)
}

func (s *Service) scope(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, bool) {
	w.Header().Set("Cache-Control", "no-store")
	org, ok := middleware.OrganizationIDFromContext(r.Context())
	_, human := authn.UserIDFromContext(r.Context())
	if !ok || !human || org == uuid.Nil {
		httputil.Error(w, apperror.NewForbidden("user and organization required"))
		return uuid.Nil, uuid.Nil, false
	}
	mismatch, err := s.queries.ActionRegionMismatch(r.Context(), sqlc.ActionRegionMismatchParams{
		OrganizationID: org, Region: s.region,
	})
	if err != nil || mismatch {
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

func (s *Service) permissions(w http.ResponseWriter, r *http.Request) {
	org, agent, ok := s.scope(w, r)
	if !ok {
		return
	}
	if r.Method == http.MethodPut {
		var req struct {
			Mode string `json:"mode"`
		}
		if !decode(w, r, &req) {
			return
		}
		actor, _ := authn.UserIDFromContext(r.Context())
		if !failed(w, s.Set(r.Context(), org, agent, actor, chi.URLParam(r, "name"), req.Mode)) {
			w.WriteHeader(http.StatusNoContent)
		}
		return
	}
	rows, err := s.queries.ListActionPermissions(r.Context(), sqlc.ListActionPermissionsParams{
		OrganizationID: org, AgentID: agent,
	})
	if failed(w, err) {
		return
	}
	modes := map[string]string{}
	for _, row := range rows {
		if c, ok := s.catalog[key{org, row.Name}]; ok && c.binding() == row.Binding {
			modes[row.Name] = row.Mode
		}
	}
	list := []map[string]string{}
	for k, c := range s.catalog {
		if k.org != org {
			continue
		}
		mode := modes[c.Name]
		if mode == "" {
			mode = "disabled"
		}
		list = append(list, map[string]string{"name": c.Name, "description": c.Description, "region": c.Region, "mode": mode})
	}
	httputil.OK(w, list)
}

func (s *Service) simulate(w http.ResponseWriter, r *http.Request) {
	org, id, ok := s.scope(w, r)
	if !ok {
		return
	}
	mode, err := s.Simulate(r.Context(), org, id, chi.URLParam(r, "name"))
	if !failed(w, err) {
		httputil.OK(w, map[string]string{"decision": mode})
	}
}

func (s *Service) decide(w http.ResponseWriter, r *http.Request) {
	org, id, ok := s.scope(w, r)
	if !ok {
		return
	}
	var req struct {
		Approved *bool `json:"approved"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Approved == nil {
		httputil.Error(w, apperror.NewBadRequest("approved required"))
		return
	}
	actor, _ := authn.UserIDFromContext(r.Context())
	if !failed(w, s.Decide(r.Context(), org, id, actor, *req.Approved)) {
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Service) pending(w http.ResponseWriter, r *http.Request) {
	org, _, ok := s.scope(w, r)
	if !ok {
		return
	}
	items, err := s.queries.ListPendingActions(r.Context(), sqlc.ListPendingActionsParams{OrganizationID: org})
	if !failed(w, err) {
		httputil.OK(w, items)
	}
}

func (s *Service) report(w http.ResponseWriter, r *http.Request) {
	org, call, ok := s.scope(w, r)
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
	var items []sqlc.ActionEvent
	var err error
	if strings.HasSuffix(r.URL.Path, "/receipts") {
		items, err = s.queries.ListActionReceipts(r.Context(), sqlc.ListActionReceiptsParams{
			OrganizationID: org, CallID: call, AfterSequence: after,
		})
	} else {
		params := sqlc.ListActionEventsParams{OrganizationID: org, AfterSequence: after}
		if call != uuid.Nil {
			params.CallID = &call
		}
		items, err = s.queries.ListActionEvents(r.Context(), params)
	}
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
