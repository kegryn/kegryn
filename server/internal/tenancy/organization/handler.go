package organization

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/identity/sessions"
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
	userID, err := authenticatedUserID(r)
	if err != nil {
		httputil.Error(w, err)
		return
	}

	req, err := helper.DecodeJSON[CreateRequest](r)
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

	req, err := helper.DecodeJSON[UpdateRequest](r)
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

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	userID, err := authenticatedUserID(r)
	if err != nil {
		httputil.Error(w, err)
		return
	}

	orgs, err := h.service.List(r.Context(), userID)
	if err != nil {
		httputil.Error(w, err)
		return
	}

	httputil.OK(w, orgs)
}

func requestIDs(r *http.Request) (uuid.UUID, uuid.UUID, error) {
	userID, err := authenticatedUserID(r)
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}

	orgID, err := uuid.Parse(chi.URLParam(r, "organization_id"))
	if err != nil {
		return uuid.Nil, uuid.Nil, apperror.NewBadRequest("invalid organization_id")
	}

	return userID, orgID, nil
}

func authenticatedUserID(r *http.Request) (uuid.UUID, error) {
	userID, ok := authn.UserIDFromContext(r.Context())
	if !ok || userID == uuid.Nil {
		return uuid.Nil, apperror.NewUnauthorized("authentication required")
	}

	return userID, nil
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
	req, err := helper.DecodeJSON[TransferRequest](r)
	if err == nil {
		err = h.service.Transfer(r.Context(), current, id, req.UserID)
	}
	if err != nil {
		httputil.Error(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
