package sessions

import (
	"context"

	"github.com/google/uuid"
	runtimepb "github.com/kegryn/kegryn/server/gen/kegryn/runtime"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/runtime/agents"
)

type RuntimeClient interface {
	StartSession(
		context.Context,
		*runtimepb.StartSessionRequest,
	) (*runtimepb.StartSessionResponse, error)
	StopSession(context.Context, *runtimepb.StopSessionRequest) (*runtimepb.StopSessionResponse, error)
}

type Service struct {
	repository *Repository
	client     RuntimeClient
	agents     *agents.Repository
}

func NewService(
	repository *Repository,
	client RuntimeClient,
	agentRepository *agents.Repository,
) *Service {
	return &Service{repository: repository, client: client, agents: agentRepository}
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
	models, err := agents.DecodeModelConfiguration(version.ModelConfiguration)
	if err != nil {
		return nil, err
	}
	ref := func(m agents.ModelReference) *runtimepb.ModelReference {
		return &runtimepb.ModelReference{
			Provider:      m.Provider,
			Model:         m.Model,
			CredentialRef: m.CredentialRef,
		}
	}
	allowed, err := s.repository.queries.AllowsCallStatus(
		ctx,
		sqlc.AllowsCallStatusParams{OrganizationID: org, AgentVersionID: versionID},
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
			return nil, err
		}
	}
	return response, nil
}

func (s *Service) Stop(ctx context.Context, organizationID, id string, generation int64) error {
	session, err := s.repository.Get(ctx, organizationID, id)
	if err != nil {
		return err
	}
	if session.Generation != generation {
		return ErrConflict
	}
	switch session.State {
	case "completed":
		return nil
	case "stopping":
	case "active":
		if err := s.repository.Transition(ctx, session, "active", "stopping"); err != nil {
			return err
		}
	default:
		return ErrConflict
	}
	response, err := s.client.StopSession(ctx, &runtimepb.StopSessionRequest{
		SessionId:  session.ID,
		Generation: uint64(generation),
	})
	if err != nil {
		return err
	}
	if response.GetGeneration() != uint64(generation) {
		return ErrConflict
	}
	return s.repository.Transition(ctx, session, "stopping", "completed")
}
