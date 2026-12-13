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
	var mismatch bool
	err := s.db.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM action_residency
   WHERE organization_id=$1 AND region<>$2)`, org, s.region).Scan(&mismatch)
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
	rows, err := s.db.Query(r.Context(), `SELECT name,configuration->>'binding',configuration->>'mode'
 FROM agent_tools WHERE organization_id=$1 AND agent_id=$2 AND operation='invoke'
 AND status='active' AND deleted_at IS NULL`, org, agent)
	if failed(w, err) {
		return
	}
	defer rows.Close()
	modes := map[string]string{}
	for rows.Next() {
		var name, binding, mode string
		if failed(w, rows.Scan(&name, &binding, &mode)) {
			return
		}
		if c, ok := s.catalog[key{org, name}]; ok && c.binding() == binding {
			modes[name] = mode
		}
	}
	if failed(w, rows.Err()) {
		return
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
	rows, err := s.db.Query(r.Context(), `SELECT json_build_object('invocation_id',i.id,'name',t.name,
 'agent_id',i.agent_id,'call_id',t.call_id,'expires_at',i.created_at+interval '30 seconds')
 FROM tool_invocations i JOIN live_external_actions t ON t.session_id=i.session_id
 AND t.tool_id=i.tool_id AND t.generation=i.session_generation
 WHERE i.organization_id=$1 AND i.state='pending' AND t.mode='approval'
 AND i.created_at>clock_timestamp()-interval '30 seconds'
 AND NOT EXISTS(SELECT 1 FROM action_decisions WHERE invocation_id=i.id)
 ORDER BY i.created_at LIMIT 100`, org)
	if failed(w, err) {
		return
	}
	items, err := pgx.CollectRows(rows, pgx.RowTo[json.RawMessage])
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
	query := `SELECT row_to_json(e) FROM action_events e WHERE organization_id=$1
 AND ($2::uuid IS NULL OR call_id=$2) AND sequence>$3 ORDER BY sequence LIMIT 1000`
	var filter any
	if call != uuid.Nil {
		filter = call
	}
	if strings.HasSuffix(r.URL.Path, "/receipts") {
		query = `SELECT row_to_json(e) FROM (SELECT DISTINCT ON (invocation_id) * FROM action_events
 WHERE organization_id=$1 AND call_id=$2 ORDER BY invocation_id,sequence DESC) e
 WHERE sequence>$3 ORDER BY sequence LIMIT 1000`
	}
	rows, err := s.db.Query(r.Context(), query, org, filter, after)
	if failed(w, err) {
		return
	}
	items, err := pgx.CollectRows(rows, pgx.RowTo[json.RawMessage])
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
