package agents

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/platform/middleware"
	"github.com/kegryn/kegryn/server/pkg/apperror"
	"github.com/kegryn/kegryn/server/pkg/httputil"
)

type Handler struct {
	service *Service
	q       *sqlc.Queries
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

func (h Handler) list(r request) (any, error) {
	return h.q.ListAgents(r.Context(), sqlc.ListAgentsParams{OrganizationID: r.org})
}

func (h Handler) get(r request) (any, error) {
	return h.q.GetAgent(r.Context(), sqlc.GetAgentParams{OrganizationID: r.org, ID: r.id})
}

func (h Handler) create(r request) (any, error) {
	var body struct {
		Name string `json:"name"`
	}
	if err := decode(r, &body); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(body.Name)
	if name == "" || len(name) > 255 {
		return nil, apperror.NewBadRequest("invalid agent name")
	}
	return h.q.CreateAgent(r.Context(), sqlc.CreateAgentParams{OrganizationID: r.org, Name: name})
}

func (h Handler) update(r request) (any, error) {
	var body struct {
		Name   *string `json:"name"`
		Status *string `json:"status"`
	}
	if err := decode(r, &body); err != nil {
		return nil, err
	}
	if body.Name == nil && body.Status == nil {
		return nil, apperror.NewBadRequest("no agent changes")
	}
	if body.Name != nil {
		*body.Name = strings.TrimSpace(*body.Name)
		if *body.Name == "" || len(*body.Name) > 255 {
			return nil, apperror.NewBadRequest("invalid agent name")
		}
	}
	if body.Status != nil && *body.Status != "active" && *body.Status != "disabled" {
		return nil, apperror.NewBadRequest("invalid agent status")
	}
	return h.q.UpdateAgent(
		r.Context(),
		sqlc.UpdateAgentParams{OrganizationID: r.org, ID: r.id, Name: body.Name, Status: body.Status},
	)
}

func (h Handler) archive(r request) (any, error) {
	return h.q.ArchiveAgent(r.Context(), sqlc.ArchiveAgentParams{OrganizationID: r.org, ID: r.id})
}

type versionResponse struct {
	sqlc.ConfiguredAgentVersion
	Models json.RawMessage `json:"model_configuration"`
}

func (h Handler) publish(r request) (any, error) {
	var body PublishRequest
	if err := decode(r, &body); err != nil {
		return nil, err
	}
	v, err := h.service.Publish(r.Context(), r.org, r.id, body)
	return versionResponse{v, v.ModelConfiguration}, err
}

func (h Handler) versions(r request) (any, error) {
	if _, err := h.get(r); err != nil {
		return nil, err
	}
	rows, err := h.q.ListAgentVersions(
		r.Context(),
		sqlc.ListAgentVersionsParams{OrganizationID: r.org, AgentID: r.id},
	)
	result := make([]versionResponse, 0, len(rows))
	for _, v := range rows {
		result = append(result, versionResponse{v, v.ModelConfiguration})
	}
	return result, err
}

func (h Handler) createCredential(r request) (any, error) {
	var body CredentialRequest
	if err := decode(r, &body); err != nil {
		return nil, err
	}
	return h.service.CreateCredential(r.Context(), r.org, body)
}

func (h Handler) credentials(r request) (any, error) {
	return h.q.ListProviderCredentials(r.Context(), sqlc.ListProviderCredentialsParams{OrganizationID: r.org})
}

func (h Handler) revoke(r request) (any, error) {
	return h.q.RevokeProviderCredential(
		r.Context(),
		sqlc.RevokeProviderCredentialParams{OrganizationID: r.org, ID: r.id},
	)
}

func (h Handler) route(r request) (any, error) {
	return h.q.GetVoiceRoute(r.Context(), sqlc.GetVoiceRouteParams{OrganizationID: r.org, PhoneNumberID: r.id})
}

func (h Handler) bind(r request) (any, error) {
	var body struct {
		Version uuid.UUID `json:"agent_version_id"`
	}
	if err := decode(r, &body); err != nil {
		return nil, err
	}
	if body.Version == uuid.Nil {
		return nil, apperror.NewBadRequest("agent version required")
	}
	return h.q.SetVoiceRoute(
		r.Context(),
		sqlc.SetVoiceRouteParams{OrganizationID: r.org, PhoneNumberID: r.id, AgentVersionID: body.Version},
	)
}

func (h Handler) unbind(r request) (any, error) {
	return h.q.RemoveVoiceRoute(
		r.Context(),
		sqlc.RemoveVoiceRouteParams{OrganizationID: r.org, PhoneNumberID: r.id},
	)
}
