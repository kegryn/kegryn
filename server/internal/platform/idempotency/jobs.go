package idempotency

import (
	"context"
	"fmt"
	"time"

	"github.com/kegryn/kegryn/server/internal/observability"
)

type CleanupJob struct {
	repository *Repository
	interval   time.Duration
}

func NewCleanupJob(repository *Repository, interval time.Duration) (*CleanupJob, error) {
	if interval <= 0 {
		return nil, fmt.Errorf("idempotency cleanup interval must be positive")
	}
	return &CleanupJob{
		repository: repository,
		interval:   interval,
	}, nil
}

func (j *CleanupJob) Run(ctx context.Context) error {
	if err := j.cleanup(ctx); err != nil {
		return fmt.Errorf("delete expired idempotency keys: %w", err)
	}
	ticker := time.NewTicker(j.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if err := j.cleanup(ctx); err != nil {
				return fmt.Errorf("delete expired idempotency keys: %w", err)
			}
		}
	}
}

func (j *CleanupJob) cleanup(ctx context.Context) (jobErr error) {
	ctx, end := observability.StartJob(ctx, "idempotency_cleanup")
	defer func() { end(jobErr) }()

	_, err := j.repository.DeleteExpired(ctx)
	return err
}
