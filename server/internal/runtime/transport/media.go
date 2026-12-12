package transport

import (
	"context"
	"math"
	"net"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	pb "github.com/kegryn/kegryn/server/gen/kegryn/runtime"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	integration "github.com/kegryn/kegryn/server/internal/integrations/runtime"
	"github.com/kegryn/kegryn/server/internal/runtime/agents"
	"github.com/kegryn/kegryn/server/internal/runtime/sessions"
	"google.golang.org/grpc"
)

type mediaServer struct {
	db txStarter
	pb.UnimplementedMediaControlServiceServer
	q       *sqlc.Queries
	clients []*integration.Client
	next    atomic.Uint64
}

func RegisterMedia(server *grpc.Server, db txStarter, q *sqlc.Queries, clients ...*integration.Client) {
	pb.RegisterMediaControlServiceServer(server, &mediaServer{db: db, q: q, clients: clients})
}

// New calls rotate through healthy endpoints. Retries must find their original boot.
func (m *mediaServer) selectWorker(
	ctx context.Context,
	owner *uuid.UUID,
) (*integration.Client, uuid.UUID, error) {
	start := m.next.Add(1) - 1
	for i := range m.clients {
		client := m.clients[(start+uint64(i))%uint64(len(m.clients))]
		probe, cancel := context.WithTimeout(ctx, time.Second)
		worker, err := client.GetStatus(probe)
		cancel()
		if err != nil || !worker.MediaBridgeConfigured {
			continue
		}
		id, err := uuid.Parse(worker.InstanceID)
		if err != nil || id == uuid.Nil {
			continue
		}
		retry := owner != nil && *owner == id
		newSession := owner == nil && worker.Available > 0
		if retry || newSession {
			return client, id, nil
		}
	}
	return nil, uuid.Nil, unavailable
}

func (m *mediaServer) service(client *integration.Client) *sessions.Service {
	return sessions.NewService(sessions.NewRepository(m.q), client, agents.NewRepository(m.q))
}

func (m *mediaServer) Attach(
	ctx context.Context,
	r *pb.AttachRequest,
) (*pb.StartSessionResponse, error) {
	sessionID, sessionErr := uuid.Parse(r.SessionId)
	orgID, orgErr := uuid.Parse(r.OrganizationId)
	callID, callErr := uuid.Parse(r.CallId)
	versionID, versionErr := uuid.Parse(r.AgentVersionId)
	if sessionErr != nil || orgErr != nil || callErr != nil || versionErr != nil {
		return nil, denied
	}
	if sessionID == uuid.Nil || !validRelayPort(r.RelayPort) {
		return nil, denied
	}

	err := m.q.EnsureRuntimeSession(ctx, sqlc.EnsureRuntimeSessionParams{
		SessionID:      sessionID,
		OrganizationID: orgID,
		CallID:         callID,
		AgentVersionID: versionID,
	})
	if err != nil {
		return nil, unavailable
	}
	row, err := m.q.GetRuntimeSession(ctx, sqlc.GetRuntimeSessionParams{ID: sessionID, OrganizationID: orgID})
	if err != nil || row.AgentVersionID != versionID || row.CallID != callID {
		return nil, denied
	}
	client, instance, err := m.selectWorker(ctx, row.RuntimeInstanceID)
	if err != nil {
		return nil, err
	}
	err = m.q.RegisterRuntimeBoot(ctx, sqlc.RegisterRuntimeBootParams{
		InstanceID: instance,
		Identity:   instance.String(),
		Endpoint:   client.Endpoint(),
	})
	if err != nil {
		return nil, unavailable
	}

	service := m.service(client)
	response, err := service.Start(ctx, orgID.String(), sessionID.String(), instance.String(), r.RelayPort)
	if err != nil {
		return nil, unavailable
	}
	if response.MediaHost == "" {
		response.MediaHost, _, _ = net.SplitHostPort(client.Endpoint())
	}
	return response, nil
}

func (m *mediaServer) Detach(ctx context.Context, r *pb.DetachRequest) (*pb.StopSessionResponse, error) {
	if r.Generation == 0 || r.Generation > math.MaxInt64 {
		return nil, denied
	}
	row, err := sessions.NewRepository(m.q).Get(ctx, r.OrganizationId, r.SessionId)
	if err != nil || row.Generation != int64(r.Generation) {
		return nil, denied
	}
	if row.State == "completed" {
		return &pb.StopSessionResponse{Generation: r.Generation}, nil
	}
	owner, err := uuid.Parse(row.RuntimeInstanceID)
	if err != nil {
		return nil, denied
	}
	client, _, err := m.selectWorker(ctx, &owner)
	if err != nil {
		return nil, err
	}
	if err := m.service(client).Stop(ctx, r.OrganizationId, r.SessionId, int64(r.Generation)); err != nil {
		return nil, unavailable
	}
	return &pb.StopSessionResponse{Generation: r.Generation}, nil
}

// Matches the private RTPengine allocation range in rtpengine.conf.
func validRelayPort(port uint32) bool {
	return port >= 30000 && port <= 39999
}
