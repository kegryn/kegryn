package telephony

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
	"github.com/kegryn/kegryn/server/internal/telephony/calls"
	"github.com/kegryn/kegryn/server/internal/telephony/carriers"
	"github.com/kegryn/kegryn/server/internal/telephony/numbers"
	"github.com/kegryn/kegryn/server/internal/telephony/recordings"
	"github.com/kegryn/kegryn/server/internal/telephony/trunks"
	"github.com/kegryn/kegryn/server/internal/telephony/webrtc"
)

func RegisterRoutes(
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
	router.Route("/carriers", func(r chi.Router) {
		r.Use(access("carriers"))
		carriers.RegisterRoutes(httpapi.Mount(r, config, "/carriers"), module.Carriers.Handler)
	})
	router.Route("/trunks", func(r chi.Router) {
		r.Use(access("trunks"))
		trunks.RegisterRoutes(httpapi.Mount(r, config, "/trunks"), module.Trunks.Handler)
	})
	router.Route("/recordings", func(r chi.Router) {
		r.Use(access("recordings"))
		recordings.RegisterRoutes(httpapi.Mount(r, config, "/recordings"), module.Recordings.Handler)
	})
	router.Route("/webrtc", func(r chi.Router) {
		r.Use(access("webrtc"))
		webrtc.RegisterRoutes(httpapi.Mount(r, config, "/webrtc"), module.WebRTC.Handler)
	})
}
