package runtime

import (
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	integration "github.com/kegryn/kegryn/server/internal/integrations/runtime"
	"github.com/kegryn/kegryn/server/internal/runtime/agents"
	"github.com/kegryn/kegryn/server/internal/runtime/placement"
	"github.com/kegryn/kegryn/server/internal/runtime/providers"
	"github.com/kegryn/kegryn/server/internal/runtime/sessions"
	"github.com/kegryn/kegryn/server/internal/runtime/tools"
	"github.com/kegryn/kegryn/server/internal/security/encryption"
)

type Module struct {
	Placement *placement.Service
	Agents    *agents.Service
	Providers *providers.Service
	Sessions  *sessions.Controller
	Tools     *tools.Service
}

func New(
	db agents.Database,
	q *sqlc.Queries,
	cipher *encryption.Cipher,
	workers []*integration.Client,
	policy *entitlements.Service,
	knowledgeEnabled bool,
) *Module {
	repo := agents.NewRepository(db, q)
	registries := make([]providers.Registry, len(workers))
	for i, worker := range workers {
		registries[i] = worker
	}
	credentials := providers.NewService(providers.NewRepository(db, q), cipher, registries...)
	fleet := placement.NewService(workers)
	return &Module{
		Placement: fleet,
		Agents:    agents.NewService(repo, credentials),
		Tools:     tools.NewService(tools.NewRepository(db, q), policy),
		Providers: credentials,
		Sessions:  sessions.NewController(db, q, fleet, credentials, policy, knowledgeEnabled),
	}
}
