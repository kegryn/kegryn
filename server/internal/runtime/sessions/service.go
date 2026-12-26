package sessions

import (
	"context"
	"errors"
	"net"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	runtimepb "github.com/kegryn/kegryn/server/gen/kegryn/runtime"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/runtime/placement"
	"github.com/kegryn/kegryn/server/internal/runtime/providers"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type RuntimeClient interface {
	StartSession(
		context.Context,
		*runtimepb.StartSessionRequest,
	) (*runtimepb.StartSessionResponse, error)
	StopSession(context.Context, *runtimepb.StopSessionRequest) (*runtimepb.StopSessionResponse, error)
}

type Service struct {
	knowledgeEnabled bool
	policy           *entitlements.Service
	providers        *providers.Service
	repository       *Repository
	client           RuntimeClient
}

func NewService(
	repository *Repository,
	client RuntimeClient,
	credentials *providers.Service,
	policy *entitlements.Service,
	knowledgeEnabled bool,
) *Service {
	return &Service{
		knowledgeEnabled: knowledgeEnabled,
		policy:           policy,
		repository:       repository,
		client:           client,
		providers:        credentials,
	}
}

// Start leaves ambiguous RPC outcomes in starting for reconciliation.
func (s *Service) Start(
	ctx context.Context,
	organizationID, id, instanceID string,
	generation int64,
	relayPort uint32,
) (*runtimepb.StartSessionResponse, error) {
	session, err := s.repository.Get(ctx, organizationID, id)
	if err != nil {
		return nil, err
	}
	if session.Generation != generation {
		return nil, ErrConflict
	}
	org, err := uuid.Parse(session.OrganizationID)
	if err != nil {
		return nil, err
	}
	models, err := providers.DecodeModelConfiguration(session.ModelConfiguration)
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
	// Admit changes pending to starting. Only the original start can safely release a refused assignment.
	fresh := session.State == "pending"
	switch session.State {
	case "pending":
		session.RuntimeInstanceID = instanceID
		session, err = s.repository.Admit(ctx, session, s.policy, s.knowledgeEnabled)
		if err != nil {
			return nil, err
		}
	case "starting", "active":
		if session.RuntimeInstanceID != instanceID {
			return nil, ErrConflict
		}
	default:
		return nil, ErrConflict
	}
	// Recheck retries as well as fresh admissions before contacting the worker.
	live, err := s.repository.queries.TrafficLive(ctx, sqlc.TrafficLiveParams{
		OrganizationID: org,
		CallID:         uuid.MustParse(session.CallID),
	})
	if err != nil {
		return nil, err
	}
	if !live {
		return nil, entitlements.ErrDenied
	}
	capture, err := s.repository.queries.GetRecording(ctx, sqlc.GetRecordingParams{
		OrganizationID: org,
		ID:             uuid.MustParse(session.ID),
	})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	request := &runtimepb.StartSessionRequest{
		RecordAudio:    capture.Status == "reserved" || capture.Status == "recording",
		SessionId:      session.ID,
		InstanceId:     instanceID,
		RelayPort:      relayPort,
		OrganizationId: session.OrganizationID,
		CallId:         session.CallID,
		AgentId:        session.AgentID,
		Generation:     uint64(session.Generation),
		Agent: &runtimepb.AgentConfiguration{
			AllowCallStatus:      session.AllowCallStatus,
			AllowKnowledgeSearch: session.AllowKnowledgeSearch,
			Instructions:         session.Instructions,
			Stt:                  ref(models.STT),
			Llm:                  ref(models.LLM),
			Tts:                  ref(models.TTS),
		},
	}
	response, err := s.client.StartSession(ctx, request)
	if err != nil {
		// Only the bridge's explicit pre-admission refusal permits reassignment.
		// Transport limits and lost replies can leave a live worker behind.
		st := status.Convert(err)
		refused := st.Code() == codes.Unavailable &&
			(st.Message() == "worker draining" || st.Message() == "worker control disconnected")
		full := st.Code() == codes.ResourceExhausted && st.Message() == "worker at capacity"
		if fresh && (refused || full) {
			if err := s.repository.release(ctx, session); err != nil {
				return nil, err
			}
			return nil, placement.ErrNoWorker
		}
		// Replay the identical assignment only. Even a subsequent refusal
		// cannot prove that the first request never reached this worker.
		if !retryAcknowledgement(ctx, err) {
			return nil, err
		}
		response, err = s.client.StartSession(ctx, request)
		if err != nil {
			return nil, err
		}
	}
	if response.GetLocalPort() < 1024 || response.GetLocalPort() > 65535 ||
		response.GetGeneration() != uint64(session.Generation) {
		return nil, ErrConflict
	}
	if session.State == "active" {
		if err := s.repository.confirmActive(ctx, session); err != nil {
			return nil, err
		}
	} else {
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
	knowledgeEnabled bool
	policy           *entitlements.Service
	providers        *providers.Service
	db               Database
	q                *sqlc.Queries
	placement        *placement.Service
}

func NewController(
	db Database,
	q *sqlc.Queries,
	workers *placement.Service,
	credentials *providers.Service,
	policy *entitlements.Service,
	knowledgeEnabled bool,
) *Controller {
	return &Controller{
		knowledgeEnabled: knowledgeEnabled,
		policy:           policy,
		db:               db,
		q:                q,
		placement:        workers,
		providers:        credentials,
	}
}

const maxAdmissionAttempts = 3

func (c *Controller) Start(
	ctx context.Context,
	row sqlc.RuntimeSession,
	port uint32,
) (*runtimepb.StartSessionResponse, error) {
	repo := NewRepository(c.db, c.q)
	attempts := 0
	for client, instance := range c.placement.Candidates(ctx, row.RuntimeInstanceID) {
		err := c.q.RegisterRuntimeBoot(ctx, sqlc.RegisterRuntimeBootParams{
			InstanceID: instance,
			Identity:   instance.String(),
			Endpoint:   client.Endpoint(),
		})
		if err != nil {
			return nil, err
		}
		service := NewService(repo, client, c.providers, c.policy, c.knowledgeEnabled)
		attempts++
		response, err := service.Start(
			ctx,
			row.OrganizationID.String(),
			row.ID.String(),
			instance.String(),
			row.Generation,
			port,
		)
		if errors.Is(err, placement.ErrNoWorker) && row.RuntimeInstanceID == nil {
			if attempts >= maxAdmissionAttempts {
				return nil, err
			}
			row.Generation++
			continue
		}
		if err != nil {
			return nil, err
		}
		if response.MediaHost == "" {
			response.MediaHost, _, _ = net.SplitHostPort(client.Endpoint())
		}
		return response, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if row.RuntimeInstanceID != nil {
		return nil, placement.ErrOwnerUnavailable
	}
	return nil, placement.ErrNoWorker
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

	if row.State != "stopping" {
		if err := repo.requestStop(ctx, row); err != nil && !errors.Is(err, ErrConflict) {
			return err
		}
		// A concurrent request may already have finished this generation.
		row, err = repo.Get(ctx, org, id)
		if err != nil {
			return err
		}
		if row.Generation != generation {
			return ErrConflict
		}
		switch row.State {
		case "completed", "cancelled", "failed":
			return nil
		case "stopping":
		default:
			return ErrConflict
		}
	}
	owner, err := uuid.Parse(row.RuntimeInstanceID)
	if err != nil {
		return ErrConflict
	}
	client, err := c.placement.Owner(ctx, owner)
	if err != nil {
		return err
	}
	request := &runtimepb.StopSessionRequest{
		SessionId:  row.ID,
		Generation: uint64(generation),
	}
	response, err := client.StopSession(ctx, request)
	if retryAcknowledgement(ctx, err) {
		response, err = client.StopSession(ctx, request)
	}
	if err != nil {
		return err
	}
	if response.GetGeneration() != uint64(generation) {
		return ErrConflict
	}
	err = repo.Transition(ctx, row, "stopping", "completed")
	if errors.Is(err, ErrConflict) {
		current, readErr := repo.Get(ctx, org, id)
		if readErr != nil {
			return readErr
		}
		if current.Generation == generation && current.State == "completed" {
			return nil
		}
	}
	return err
}

// The bridge caches admission replies and completed stops by generation.
// Bound recovery to one replay within the caller's original deadline.
func retryAcknowledgement(ctx context.Context, err error) bool {
	switch status.Code(err) {
	case codes.Unavailable, codes.DeadlineExceeded:
		select {
		case <-ctx.Done():
			return false
		case <-time.After(100 * time.Millisecond):
			return ctx.Err() == nil
		}
	default:
		return false
	}
}
