package organization

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/identity/sessions"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
	"github.com/kegryn/kegryn/server/internal/security/authn"
	"github.com/kegryn/kegryn/server/pkg/apperror"
	"github.com/kegryn/kegryn/server/pkg/helper"
	"github.com/kegryn/kegryn/server/pkg/httputil"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	userID, err := authn.RequireUserID(r.Context())
	if err != nil {
		httputil.Error(w, err)
		return
	}

	req, err := helper.DecodeJSON[CreateOrganization](r)
	if err != nil {
		httputil.Error(w, err)
		return
	}

	org, err := h.service.Create(r.Context(), userID, req)
	if err != nil {
		httputil.Error(w, err)
		return
	}

	httputil.Created(w, org)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	userID, orgID, err := requestIDs(r)
	if err != nil {
		httputil.Error(w, err)
		return
	}

	org, err := h.service.Get(r.Context(), userID, orgID)
	if err != nil {
		httputil.Error(w, err)
		return
	}

	httputil.OK(w, org)
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	userID, orgID, err := requestIDs(r)
	if err != nil {
		httputil.Error(w, err)
		return
	}

	req, err := helper.DecodeJSON[UpdateOrganization](r)
	if err != nil {
		httputil.Error(w, err)
		return
	}

	org, err := h.service.Update(r.Context(), userID, orgID, req)
	if err != nil {
		httputil.Error(w, err)
		return
	}

	httputil.OK(w, org)
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	userID, orgID, err := requestIDs(r)
	if err != nil {
		httputil.Error(w, err)
		return
	}

	if err := h.service.Delete(r.Context(), userID, orgID); err != nil {
		httputil.Error(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) List(ctx context.Context, _ *struct{}) (*ListOrganizationsOutput, error) {
	userID, err := authn.RequireUserID(ctx)
	if err != nil {
		return nil, httpapi.Failure(err)
	}
	orgs, err := h.service.List(ctx, userID)
	if err != nil {
		return nil, httpapi.Failure(err)
	}
	return &ListOrganizationsOutput{Body: httpapi.Success[[]Organization]{Success: true, Data: orgs}}, nil
}

func requestIDs(r *http.Request) (uuid.UUID, uuid.UUID, error) {
	userID, err := authn.RequireUserID(r.Context())
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}

	orgID, err := uuid.Parse(chi.URLParam(r, "organization_id"))
	if err != nil {
		return uuid.Nil, uuid.Nil, apperror.NewBadRequest("invalid organization_id")
	}

	return userID, orgID, nil
}

func (h *Handler) Transfer(w http.ResponseWriter, r *http.Request) {
	_, id, err := requestIDs(r)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	current, err := sessions.FromRequest(r)
	if err != nil {
		httputil.Error(w, apperror.NewUnauthorized("user session required"))
		return
	}
	req, err := helper.DecodeJSON[TransferOwnership](r)
	if err == nil {
		err = h.service.Transfer(r.Context(), current, id, req.UserID)
	}
	if err != nil {
		httputil.Error(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
