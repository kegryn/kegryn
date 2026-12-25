package telephony

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	opensipsintegration "github.com/kegryn/kegryn/server/internal/integrations/opensips"
	"github.com/kegryn/kegryn/server/internal/platform/storage"
	"github.com/kegryn/kegryn/server/internal/security/encryption"
	"github.com/kegryn/kegryn/server/internal/telephony/calls"
	"github.com/kegryn/kegryn/server/internal/telephony/carriers"
	"github.com/kegryn/kegryn/server/internal/telephony/numbers"
	"github.com/kegryn/kegryn/server/internal/telephony/recordings"
	"github.com/kegryn/kegryn/server/internal/telephony/routing"
	"github.com/kegryn/kegryn/server/internal/telephony/trunks"
	"github.com/kegryn/kegryn/server/internal/telephony/webrtc"
)

type Dependencies struct {
	Policy           *entitlements.Service
	DB               *pgxpool.Pool
	Queries          *sqlc.Queries
	OpenSIPS         *opensipsintegration.Client
	CredentialCipher *encryption.Cipher
	WebRTCService    *webrtc.Service
	RecordingStorage *storage.Service
}

type Module struct {
	Carriers   CarriersModule
	Calls      CallsModule
	Numbers    NumbersModule
	WebRTC     WebRTCModule
	Recordings RecordingsModule
	Routing    RoutingModule
	Trunks     TrunksModule
}

type CarriersModule struct {
	Repository *carriers.Repository
	Service    *carriers.Service
	Handler    *carriers.Handler
}

type CallsModule struct {
	Repository *calls.Repository
	Service    *calls.Service
	Handler    *calls.Handler
	Consumer   *calls.Consumer
}

type NumbersModule struct {
	Repository *numbers.Repository
	Service    *numbers.Service
	Handler    *numbers.Handler
}

type WebRTCModule struct {
	Service *webrtc.Service
	Handler *webrtc.Handler
}

type RecordingsModule struct {
	Repository *recordings.Repository
	Service    *recordings.Service
	Handler    *recordings.Handler
}

type RoutingModule struct {
	Repository *routing.Repository
	Service    *routing.Service
}

type TrunksModule struct {
	Repository *trunks.Repository
	Service    *trunks.Service
	Handler    *trunks.Handler
}

func New(deps Dependencies) (*Module, error) {
	routingRepository := routing.NewRepository(deps.Queries)
	routingService := routing.NewService(routingRepository, deps.Policy)

	callsRepository := calls.NewRepository(deps.DB, deps.Queries)
	callsService := calls.NewService(callsRepository, routingService, deps.OpenSIPS, deps.Policy)

	numbersRepository := numbers.NewRepository(deps.Queries)
	numbersService := numbers.NewService(numbersRepository)

	recordingsRepository := recordings.NewRepository(deps.DB)
	recordingsService := recordings.NewService(
		recordingsRepository,
		deps.RecordingStorage,
	)

	trunksRepository := trunks.NewRepository(deps.Queries)
	trunksService := trunks.NewService(
		trunksRepository,
		deps.DB,
		deps.CredentialCipher,
	)

	carrierRepository := carriers.NewRepository(deps.Queries)
	carrierService := carriers.NewService(carrierRepository)

	return &Module{
		Carriers: CarriersModule{
			Repository: carrierRepository,
			Service:    carrierService,
			Handler:    carriers.NewHandler(carrierService),
		},
		Calls: CallsModule{
			Repository: callsRepository,
			Service:    callsService,
			Handler:    calls.NewHandler(callsService),
			Consumer:   calls.NewConsumer(callsService),
		},
		Numbers: NumbersModule{
			Repository: numbersRepository,
			Service:    numbersService,
			Handler:    numbers.NewHandler(numbersService),
		},
		Routing: RoutingModule{
			Repository: routingRepository,
			Service:    routingService,
		},
		Recordings: RecordingsModule{
			Repository: recordingsRepository,
			Service:    recordingsService,
			Handler:    recordings.NewHandler(recordingsService),
		},
		Trunks: TrunksModule{
			Repository: trunksRepository,
			Service:    trunksService,
			Handler:    trunks.NewHandler(trunksService),
		},
		WebRTC: WebRTCModule{
			Service: deps.WebRTCService,
			Handler: webrtc.NewHandler(deps.WebRTCService),
		},
	}, nil
}
