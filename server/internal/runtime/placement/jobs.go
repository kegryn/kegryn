package placement

import (
	"context"
	"time"

	"github.com/google/uuid"
	"golang.org/x/sync/errgroup"
)

const (
	pollInterval      = time.Second
	statusTTL         = 5 * time.Second
	maxParallelProbes = 8
)

// Run refreshes each worker immediately and then periodically. A failed
// probe removes it from admission without waiting for the cache to expire.
func (s *Service) Run(ctx context.Context) {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for ctx.Err() == nil {
		s.refresh(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Service) refresh(ctx context.Context) {
	var probes errgroup.Group
	probes.SetLimit(maxParallelProbes)
	for i := range s.workers {
		if ctx.Err() != nil {
			break
		}
		probes.Go(func() error {
			w := &s.workers[i]
			status, err := probeStatus(ctx, w.client)
			id, parseErr := uuid.Parse(status.InstanceID)
			s.mu.Lock()
			defer s.mu.Unlock()
			if err != nil || parseErr != nil || id == uuid.Nil {
				w.checked = time.Time{}
				return nil
			}
			w.id, w.status, w.checked = id, status, time.Now()
			return nil
		})
	}
	_ = probes.Wait()
}
