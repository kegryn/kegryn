package placement

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	integration "github.com/kegryn/kegryn/server/internal/integrations/runtime"
)

type Service struct {
	clients []*integration.Client
	next    atomic.Uint64
}

func NewService(clients []*integration.Client) *Service {
	return &Service{clients: clients}
}

// New calls rotate through healthy endpoints. Retries must find their original boot.
func (m *Service) Select(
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
	return nil, uuid.Nil, ErrNoCapacity
}
