package calls

import (
	"context"
	"time"

	"golang.org/x/sync/errgroup"
)

// A dialog timeout covers control-plane outages. Recheck live calls for
// emergency stops and shorter policies, including calls without a worker.
func (s *Service) EnforceTraffic(ctx context.Context, report func(error)) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.repo.queries.RenewTraffic(ctx); err != nil && ctx.Err() == nil {
				report(err)
			}
			if err := s.stopBlocked(ctx); err != nil && ctx.Err() == nil {
				report(err)
			}
		}
	}
}

func (s *Service) stopBlocked(ctx context.Context) error {
	rows, err := s.repo.queries.BlockedOutboundCalls(ctx)
	if err != nil {
		return err
	}
	var group errgroup.Group
	group.SetLimit(16)
	for _, call := range rows {
		if ctx.Err() != nil {
			break
		}
		group.Go(func() error {
			op, cancel := context.WithTimeout(ctx, 2*time.Second)
			defer cancel()
			return s.opensips.Hangup(op, *call.SipCallID)
		})
	}
	return group.Wait()
}
