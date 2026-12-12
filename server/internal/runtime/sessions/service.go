package sessions

import (
	"context"
	"errors"
	"net"
	"time"

	"github.com/google/uuid"
	runtimepb "github.com/kegryn/kegryn/server/gen/kegryn/runtime"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	integration "github.com/kegryn/kegryn/server/internal/integrations/runtime"
	"github.com/kegryn/kegryn/server/internal/runtime/agents"
	"github.com/kegryn/kegryn/server/internal/runtime/placement"
	"github.com/kegryn/kegryn/server/internal/runtime/providers"
)

type RuntimeClient interface {
	StartSession(
		context.Context,
		*runtimepb.StartSessionRequest,
	) (*runtimepb.StartSessionResponse, error)
	StopSession(context.Context, *runtimepb.StopSessionRequest) (*runtimepb.StopSessionResponse, error)
}

type Service struct {
	providers  *providers.Service
	repository *Repository
	client     RuntimeClient
	agents     *agents.Repository
}

func NewService(
	repository *Repository,
	client RuntimeClient,
	agentRepository *agents.Repository,
	credentials *providers.Service,
) *Service {
	return &Service{
		repository: repository,
		client:     client,
		agents:     agentRepository,
		providers:  credentials,
	}
}

// Start leaves ambiguous RPC outcomes in starting for reconciliation.
func (s *Service) Start(
	ctx context.Context,
	organizationID, id, instanceID string,
	relayPort uint32,
) (*runtimepb.StartSessionResponse, error) {
	session, err := s.repository.Get(ctx, organizationID, id)
	if err != nil {
		return nil, err
	}
	org, err := uuid.Parse(session.OrganizationID)
	if err != nil {
		return nil, err
	}
	versionID, err := uuid.Parse(session.AgentVersionID)
	if err != nil {
		return nil, err
	}
	version, err := s.agents.GetVersion(ctx, org, versionID)
	if err != nil {
		return nil, err
	}
	models, err := providers.DecodeModelConfiguration(version.ModelConfiguration)
	if err != nil {
		return nil, err
	}
	keys := make(map[providers.ModelReference]string)
	for _, m := range []providers.ModelReference{models.STT, models.LLM, models.TTS} {
		key, err := s.providers.Resolve(ctx, org, m)
		if err != nil {
			return nil, err
		}
		keys[m] = key
	}
	ref := func(m providers.ModelReference) *runtimepb.ModelReference {
		return &runtimepb.ModelReference{
			Provider:      m.Provider,
			Model:         m.Model,
			CredentialRef: m.CredentialRef,
			Credential:    keys[m],
		}
	}
	allowed, err := s.repository.queries.AllowsCallStatus(
		ctx,
		sqlc.AllowsCallStatusParams{
			OrganizationID: org,
			AgentVersionID: versionID,
		},
	)
	if err != nil {
		return nil, err
	}
	switch session.State {
	case "pending":
		session.RuntimeInstanceID = instanceID
		if err := s.repository.Admit(ctx, session); err != nil {
			return nil, err
		}
	case "starting", "active":
		if session.RuntimeInstanceID != instanceID {
			return nil, ErrConflict
		}
	default:
		return nil, ErrConflict
	}
	response, err := s.client.StartSession(ctx, &runtimepb.StartSessionRequest{
		SessionId:      session.ID,
		InstanceId:     instanceID,
		RelayPort:      relayPort,
		OrganizationId: session.OrganizationID,
		CallId:         session.CallID,
		AgentVersionId: session.AgentVersionID,
		Generation:     uint64(session.Generation),
		Agent: &runtimepb.AgentConfiguration{
			AllowCallStatus: allowed,
			Instructions:    version.Instructions,
			Stt:             ref(models.STT),
			Llm:             ref(models.LLM),
			Tts:             ref(models.TTS),
		},
	})
	if err != nil {
		return nil, err
	}
	if response.GetLocalPort() == 0 || response.GetLocalPort() > 65535 ||
		response.GetGeneration() != uint64(session.Generation) {
		return nil, ErrConflict
	}
	if session.State != "active" {
		if err := s.repository.Transition(ctx, session, "starting", "active"); err != nil {
			// A stop can race the worker's acknowledgement. Close the admitted leg.
			if errors.Is(err, ErrConflict) {
				cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
				defer cancel()
				_, _ = s.client.StopSession(
					cleanup,
					&runtimepb.StopSessionRequest{
						SessionId:  session.ID,
						Generation: uint64(session.Generation),
					},
				)
			}

			return nil, err
		}
	}
	return response, nil
}

// Controller shares placement and generation checks across HTTP and gRPC.
type Controller struct {
	providers *providers.Service
	db        Database
	q         *sqlc.Queries
	placement *placement.Service
	agents    *agents.Repository
}

func NewController(
	db Database,
	q *sqlc.Queries,
	workers *placement.Service,
	repo *agents.Repository,
	credentials *providers.Service,
) *Controller {
	return &Controller{
		db:        db,
		q:         q,
		placement: workers,
		agents:    repo,
		providers: credentials,
	}
}

func (c *Controller) service(client *integration.Client) *Service {
	return NewService(NewRepository(c.db, c.q), client, c.agents, c.providers)
}

func (c *Controller) Start(
	ctx context.Context,
	row sqlc.RuntimeSession,
	port uint32,
) (*runtimepb.StartSessionResponse, error) {
	client, instance, err := c.placement.Select(ctx, row.RuntimeInstanceID)
	if err != nil {
		return nil, err
	}
	err = c.q.RegisterRuntimeBoot(ctx, sqlc.RegisterRuntimeBootParams{
		InstanceID: instance,
		Identity:   instance.String(),
		Endpoint:   client.Endpoint(),
	})
	if err != nil {
		return nil, err
	}

	service := c.service(client)
	response, err := service.Start(ctx, row.OrganizationID.String(), row.ID.String(), instance.String(), port)
	if err != nil {
		return nil, err
	}
	if response.MediaHost == "" {
		response.MediaHost, _, _ = net.SplitHostPort(client.Endpoint())
	}
	return response, nil
}

func (c *Controller) Stop(ctx context.Context, org, id string, generation int64) error {
	repo := NewRepository(c.db, c.q)
	row, err := repo.Get(ctx, org, id)
	if err != nil {
		return conflict(err)
	}
	if row.Generation != generation {
		return ErrConflict
	}

	// Disable renewals and tool grants before making any network requests.
	switch row.State {
	case "completed", "cancelled", "failed":
		return nil
	case "pending":
		_, err := transition(
			ctx,
			c.db,
			(*sqlc.Queries).CancelPendingSession,
			sqlc.CancelPendingSessionParams{
				OrganizationID: uuid.MustParse(row.OrganizationID),
				ID:             uuid.MustParse(row.ID),
				Generation:     generation,
			},
			generation,
		)
		return conflict(err)
	case "starting", "active":
		if err := repo.Transition(ctx, row, row.State, "stopping"); err != nil {
			return err
		}
	case "stopping":
	default:
		return ErrConflict
	}
	owner, err := uuid.Parse(row.RuntimeInstanceID)
	if err != nil {
		return ErrConflict
	}
	client, _, err := c.placement.Select(ctx, &owner)
	if err != nil {
		return err
	}
	response, err := client.StopSession(
		ctx,
		&runtimepb.StopSessionRequest{
			SessionId:  row.ID,
			Generation: uint64(generation),
		},
	)
	if err != nil {
		return err
	}
	if response.GetGeneration() != uint64(generation) {
		return ErrConflict
	}
	return repo.Transition(ctx, row, "stopping", "completed")
}
