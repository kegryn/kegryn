package sessions

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/platform/middleware"
	"github.com/kegryn/kegryn/server/pkg/apperror"
	"github.com/kegryn/kegryn/server/pkg/helper"
	"github.com/kegryn/kegryn/server/pkg/httputil"
)

func (c *Controller) handleSession(w http.ResponseWriter, r *http.Request) {
	org, ok := middleware.OrganizationIDFromContext(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if !ok || err != nil {
		httputil.Error(w, apperror.NewBadRequest("invalid session identity"))
		return
	}

	params := sqlc.GetRuntimeSessionParams{
		OrganizationID: org,
		ID:             id,
	}
	row, err := c.q.GetRuntimeSession(r.Context(), params)
	if errors.Is(err, pgx.ErrNoRows) {
		httputil.Error(w, apperror.NewNotFound("session not found"))
		return
	}
	if err != nil {
		httputil.Error(w, err)
		return
	}

	if r.Method == http.MethodPost {
		req, err := helper.DecodeJSON[struct {
			Generation int64 `json:"generation"`
		}](r)
		if err != nil || req.Generation < 1 {
			httputil.Error(w, apperror.NewBadRequest("generation required"))
			return
		}

		err = c.Stop(r.Context(), org.String(), id.String(), req.Generation)
		if errors.Is(err, ErrConflict) {
			httputil.Error(w, apperror.NewConflict("session state or generation changed"))
			return
		}
		if err != nil {
			httputil.Error(w, err)
			return
		}

		row, err = c.q.GetRuntimeSession(r.Context(), params)
		if err != nil {
			httputil.Error(w, err)
			return
		}
	}

	httputil.OK(w, row)
}
