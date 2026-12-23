package agents

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/pgconv"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/platform/middleware"
	"github.com/kegryn/kegryn/server/internal/runtime/providers"
	"github.com/kegryn/kegryn/server/pkg/apperror"
	"github.com/kegryn/kegryn/server/pkg/httputil"
	"github.com/kegryn/kegryn/server/pkg/listquery"
)

type Handler struct {
	service *Service
}

type request struct {
	*http.Request
	org, id uuid.UUID
}

func handle(fn func(request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		org, ok := middleware.OrganizationIDFromContext(r.Context())
		if !ok {
			httputil.Error(w, apperror.NewForbidden("organization required"))
			return
		}

		var id uuid.UUID
		if raw := chi.URLParam(r, "id"); raw != "" {
			var err error
			id, err = uuid.Parse(raw)
			if err != nil {
				httputil.Error(w, apperror.NewBadRequest("invalid id"))
				return
			}
		}

		r.Body = http.MaxBytesReader(w, r.Body, 128<<10)
		result, err := fn(request{r, org, id})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			httputil.Error(w, apperror.NewNotFound("runtime resource not found"))
		case err != nil:
			httputil.Error(w, err)
		case r.Method == http.MethodPost:
			httputil.Created(w, result)
		case r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		default:
			httputil.OK(w, result)
		}
	}
}

func decode(r request, v any) error {
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(new(any)) != io.EOF {
		return apperror.NewBadRequest("invalid request body")
	}
	return nil
}

func response(row sqlc.ConfiguredAgent) (Agent, error) {
	var models *providers.ModelConfiguration
	if len(row.ModelConfiguration) > 0 {
		if err := json.Unmarshal(row.ModelConfiguration, &models); err != nil {
			return Agent{}, err
		}
	}
	var toolID *string
	if row.CallStatusToolID != nil {
		toolID = new(row.CallStatusToolID.String())
	}
	return Agent{
		ID:               row.ID,
		OrganizationID:   row.OrganizationID,
		Name:             row.Name,
		Instructions:     row.Instructions,
		Status:           row.Status,
		CreatedAt:        row.CreatedAt.Time,
		UpdatedAt:        row.UpdatedAt.Time,
		DeletedAt:        pgconv.TimestamptzToTimePtr(row.DeletedAt),
		Ready:            row.Ready,
		Models:           models,
		AllowCallStatus:  row.AllowCallStatus,
		CallStatusToolID: toolID,
	}, nil
}

func (h Handler) list(w http.ResponseWriter, r *http.Request) {
	org, ok := middleware.OrganizationIDFromContext(r.Context())
	if !ok {
		httputil.Error(w, apperror.NewForbidden("organization required"))
		return
	}
	req, err := parseFilters(r.URL.Query())
	if err != nil {
		httputil.Error(w, err)
		return
	}
	rows, err := h.service.List(r.Context(), org, req)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	result := make([]Agent, 0, len(rows))
	for _, row := range rows {
		agent, err := response(row)
		if err != nil {
			httputil.Error(w, err)
			return
		}
		result = append(result, agent)
	}
	httputil.JSON(w, http.StatusOK, listquery.Collection(result, req.Limit, req.Offset))
}

func (h Handler) get(r request) (any, error) {
	row, err := h.service.repository.queries.GetAgent(r.Context(), sqlc.GetAgentParams{
		OrganizationID: r.org,
		ID:             r.id,
	})
	if err != nil {
		return nil, err
	}
	return response(row)
}

func (h Handler) save(r request) (any, error) {
	var body SaveRequest
	if err := decode(r, &body); err != nil {
		return nil, err
	}
	if r.Method == http.MethodPatch && r.id == uuid.Nil {
		return nil, apperror.NewBadRequest("invalid agent id")
	}
	row, err := h.service.Save(r.Context(), r.org, r.id, body)
	if err != nil {
		return nil, err
	}
	return response(row)
}

func (h Handler) archive(r request) (any, error) {
	return h.service.repository.queries.ArchiveAgent(r.Context(), sqlc.ArchiveAgentParams{
		OrganizationID: r.org,
		ID:             r.id,
	})
}
