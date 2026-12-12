package placement

import (
	"context"
	"iter"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	pb "github.com/kegryn/kegryn/server/gen/kegryn/runtime"
	integration "github.com/kegryn/kegryn/server/internal/integrations/runtime"
)

type Worker interface {
	Endpoint() string
	GetStatus(context.Context) (integration.Status, error)
	StartSession(context.Context, *pb.StartSessionRequest) (*pb.StartSessionResponse, error)
	StopSession(context.Context, *pb.StopSessionRequest) (*pb.StopSessionResponse, error)
}

type Service struct {
	clients []Worker
	next    atomic.Uint64
}

func NewService[T Worker](clients []T) *Service {
	s := &Service{}
	for _, client := range clients {
		s.clients = append(s.clients, client)
	}
	return s
}

// Candidates probes each endpoint at most once. A restarted process at the
// same address has a new boot ID and cannot take over an existing session.
func (s *Service) Candidates(ctx context.Context, owner *uuid.UUID) iter.Seq2[Worker, uuid.UUID] {
	return func(yield func(Worker, uuid.UUID) bool) {
		start := s.next.Add(1) - 1
		seen := make(map[uuid.UUID]bool)
		for i := range s.clients {
			if ctx.Err() != nil {
				return
			}
			client := s.clients[(start+uint64(i))%uint64(len(s.clients))]
			probe, cancel := context.WithTimeout(ctx, time.Second)
			status, err := client.GetStatus(probe)
			cancel()
			if err != nil {
				continue
			}
			id, err := uuid.Parse(status.InstanceID)
			if err != nil || id == uuid.Nil || seen[id] {
				continue
			}
			if owner != nil {
				// Even a full or draining worker must accept teardown.
				if *owner == id {
					yield(client, id)
					return
				}
				continue
			}
			if !status.Ready() || status.Available == 0 {
				continue
			}
			seen[id] = true
			if !yield(client, id) {
				return
			}
		}
	}
}

func (s *Service) Owner(ctx context.Context, id uuid.UUID) (Worker, error) {
	for client := range s.Candidates(ctx, &id) {
		return client, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return nil, ErrOwnerUnavailable
}
