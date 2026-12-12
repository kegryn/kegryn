package sessions

import (
	"context"

	runtimepb "github.com/kegryn/kegryn/server/gen/kegryn/runtime"
)

type RuntimeClient interface {
	StartSession(context.Context, *runtimepb.StartSessionRequest) (*runtimepb.StartSessionResponse, error)
	StopSession(context.Context, *runtimepb.StopSessionRequest) (*runtimepb.StopSessionResponse, error)
}

type Service struct {
	repository *Repository
	client     RuntimeClient
}

func NewService(repository *Repository, client RuntimeClient) *Service {
	return &Service{repository: repository, client: client}
}

// Start leaves ambiguous RPC outcomes in starting for reconciliation.
func (s *Service) Start(ctx context.Context, organizationID, id, instanceID string) error {
	session, err := s.repository.Get(ctx, organizationID, id)
	if err != nil {
		return err
	}
	session.RuntimeInstanceID = instanceID
	if err := s.repository.Admit(ctx, session); err != nil {
		return err
	}
	response, err := s.client.StartSession(ctx, &runtimepb.StartSessionRequest{
		SessionId:      session.ID,
		OrganizationId: session.OrganizationID,
		CallId:         session.CallID,
		AgentVersionId: session.AgentVersionID,
		Generation:     uint64(session.Generation),
	})
	if err != nil {
		return err
	}
	if response.GetGeneration() != uint64(session.Generation) {
		return ErrConflict
	}
	return s.repository.Transition(ctx, session, "starting", "active")
}

func (s *Service) Stop(ctx context.Context, organizationID, id string, generation int64) error {
	session, err := s.repository.Get(ctx, organizationID, id)
	if err != nil {
		return err
	}
	if session.Generation != generation {
		return ErrConflict
	}
	if err := s.repository.Transition(ctx, session, "active", "stopping"); err != nil {
		return err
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
