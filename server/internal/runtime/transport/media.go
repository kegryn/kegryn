package transport

import (
	"context"
	"errors"
	"math"

	"github.com/google/uuid"
	pb "github.com/kegryn/kegryn/server/gen/kegryn/runtime"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/billing/wallet"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/observability"
	"github.com/kegryn/kegryn/server/internal/runtime/sessions"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type mediaServer struct {
	db txStarter
	pb.UnimplementedMediaControlServiceServer
	q          *sqlc.Queries
	controller *sessions.Controller
}

func RegisterMedia(
	server *grpc.Server,
	db txStarter,
	q *sqlc.Queries,
	controller *sessions.Controller,
) {
	pb.RegisterMediaControlServiceServer(server, &mediaServer{
		db:         db,
		q:          q,
		controller: controller,
	})
}

func (m *mediaServer) Attach(
	ctx context.Context,
	r *pb.AttachRequest,
) (_ *pb.StartSessionResponse, resultErr error) {
	ctx, finish := observability.BeginDecision(ctx, "telephony", "media_attach", denied)
	defer func() { finish(resultErr) }()

	sessionID, sessionErr := uuid.Parse(r.SessionId)
	orgID, orgErr := uuid.Parse(r.OrganizationId)
	callID, callErr := uuid.Parse(r.CallId)
	agentID, agentErr := uuid.Parse(r.AgentId)
	if sessionErr != nil || orgErr != nil || callErr != nil || agentErr != nil {
		return nil, denied
	}
	if sessionID == uuid.Nil || !validRelayPort(r.RelayPort) {
		return nil, denied
	}

	err := sessions.Ensure(ctx, m.db, sqlc.EnsureRuntimeSessionParams{
		SessionID:      sessionID,
		OrganizationID: orgID,
		CallID:         callID,
		AgentID:        agentID,
	})
	if err != nil {
		return nil, unavailable
	}
	row, err := m.q.GetRuntimeSession(ctx, sqlc.GetRuntimeSessionParams{
		ID:             sessionID,
		OrganizationID: orgID,
	})
	if err != nil || row.AgentID != agentID || row.CallID != callID {
		return nil, denied
	}
	response, err := m.controller.Start(ctx, row, r.RelayPort)
	if errors.Is(err, wallet.ErrFunds) {
		return nil, toolError(err)
	}
	if errors.Is(err, entitlements.ErrCallLimit) {
		return nil, status.Error(codes.ResourceExhausted, "organization call limit reached")
	}
	if errors.Is(err, entitlements.ErrDenied) {
		return nil, denied
	}
	if err != nil {
		return nil, unavailable
	}
	return response, nil
}

func (m *mediaServer) Detach(
	ctx context.Context,
	r *pb.DetachRequest,
) (_ *pb.StopSessionResponse, resultErr error) {
	ctx, finish := observability.BeginDecision(ctx, "telephony", "media_detach", denied)
	defer func() { finish(resultErr) }()

	if r.Generation == 0 || r.Generation > math.MaxInt64 {
		return nil, denied
	}
	err := m.controller.Stop(ctx, r.OrganizationId, r.SessionId, int64(r.Generation))
	if errors.Is(err, sessions.ErrConflict) {
		return nil, denied
	}
	if err != nil {
		return nil, unavailable
	}
	return &pb.StopSessionResponse{Generation: r.Generation}, nil
}

// Matches the private RTPengine allocation range in rtpengine.conf.
func validRelayPort(port uint32) bool {
	return port >= 30000 && port <= 39999
}
