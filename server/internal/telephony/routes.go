package telephony

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
	"github.com/kegryn/kegryn/server/internal/telephony/calls"
	"github.com/kegryn/kegryn/server/internal/telephony/numbers"
	"github.com/kegryn/kegryn/server/internal/telephony/recordings"
	"github.com/kegryn/kegryn/server/internal/telephony/trunks"
	"github.com/kegryn/kegryn/server/internal/telephony/webrtc"
)

func RegisterRoutes(
	router chi.Router,
	config huma.Config,
	module *Module,
	organizationAccess func(string) func(http.Handler) http.Handler,
	idempotency func(http.Handler) http.Handler,
) {
	RegisterOperations(router, config, module, organizationAccess, idempotency)
	recordings.RegisterRoutes(
		router,
		module.Recordings.Handler,
		organizationAccess("recordings"),
	)

	webrtc.RegisterRoutes(
		router,
		module.WebRTC.Handler,
		organizationAccess("webrtc"),
	)
}

func RegisterOperations(
	router chi.Router,
	config huma.Config,
	module *Module,
	access func(string) func(http.Handler) http.Handler,
	idempotency func(http.Handler) http.Handler,
) {
	router.Route("/calls", func(r chi.Router) {
		r.Use(access("calls"))
		calls.RegisterRoutes(httpapi.Mount(r, config, "/calls"), module.Calls.Handler, idempotency)
	})
	router.Route("/numbers", func(r chi.Router) {
		r.Use(access("numbers"))
		numbers.RegisterRoutes(httpapi.Mount(r, config, "/numbers"), module.Numbers.Handler, idempotency)
	})
	router.Route("/trunks", func(r chi.Router) {
		r.Use(access("trunks"))
		trunks.RegisterRoutes(httpapi.Mount(r, config, "/trunks"), module.Trunks.Handler)
	})
}
