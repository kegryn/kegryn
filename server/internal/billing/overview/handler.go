package overview

import (
	"net/http"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/billing/subscriptions"
	"github.com/kegryn/kegryn/server/internal/billing/wallet"
	"github.com/kegryn/kegryn/server/pkg/httputil"
)

type Handler struct {
	Entitlements  *entitlements.Service
	Subscriptions *subscriptions.Service
	Wallet        *wallet.Reader
}

func (h Handler) Get(w http.ResponseWriter, r *http.Request, org uuid.UUID) {
	ctx := r.Context()
	view, ok := h.Entitlements.CurrentView(w, r, org)
	if !ok {
		return
	}
	sub, err := h.Subscriptions.Current(ctx, org)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	wallet, err := h.Wallet.Read(ctx, org)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	httputil.OK(w, map[string]any{
		"organization_id": org,
		"currency":        "USD",
		"entitlements":    view,
		"wallet":          wallet,
		"subscription":    sub,
	})
}
