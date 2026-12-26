package telephony

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/telephony/calls"
	"github.com/kegryn/kegryn/server/internal/telephony/carriers"
	"github.com/kegryn/kegryn/server/internal/telephony/numbers"
	"github.com/kegryn/kegryn/server/internal/telephony/recordings"
	"github.com/kegryn/kegryn/server/internal/telephony/trunks"
	"github.com/kegryn/kegryn/server/internal/telephony/webrtc"
)

func RegisterRoutes(
	router chi.Router,
	module *Module,
	access func(string) func(http.Handler) http.Handler,
	idempotency func(http.Handler) http.Handler,
) {
	calls.RegisterRoutes(
		router,
		module.Calls.Handler,
		access("calls"),
		idempotency,
	)
	numbers.RegisterRoutes(
		router,
		module.Numbers.Handler,
		access("numbers"),
		idempotency,
	)
	carriers.RegisterRoutes(
		router,
		module.Carriers.Handler,
		access("carriers"),
	)
	trunks.RegisterRoutes(
		router,
		module.Trunks.Handler,
		access("trunks"),
	)
	recordings.RegisterRoutes(
		router,
		module.Recordings.Handler,
		access("recordings"),
	)
	webrtc.RegisterRoutes(
		router,
		module.WebRTC.Handler,
		access("webrtc"),
	)
}
