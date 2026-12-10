package worker

import (
	"context"
	"fmt"
	"time"

	"github.com/kegryn/kegryn/server/internal/platform/retention"
	"github.com/kegryn/kegryn/server/internal/telephony/recordings"
)

type RetentionCleanupJob struct {
	repo       *retention.Repository
	recordings *recordings.Service
	config     retention.CleanupJobConfig
	now        func() time.Time
}

func NewRetentionCleanupJob(repo *retention.Repository, recordingService *recordings.Service, config retention.CleanupJobConfig) (*RetentionCleanupJob, error) {
	if repo == nil || recordingService == nil {
		return nil, fmt.Errorf("retention repository and recording service are required")
	}
	if config.Interval <= 0 || config.BatchSize <= 0 {
		return nil, fmt.Errorf("retention cleanup interval and batch size must be positive")
	}
	return &RetentionCleanupJob{repo: repo, recordings: recordingService, config: config, now: time.Now}, nil
}

func (j *RetentionCleanupJob) Run(ctx context.Context) error {
	if err := j.runOnce(ctx); err != nil {
		return err
	}
	ticker := time.NewTicker(j.config.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if err := j.runOnce(ctx); err != nil {
				return err
			}
		}
	}
}

func (j *RetentionCleanupJob) runOnce(ctx context.Context) error {
	policies, err := j.repo.ListEffectiveRecordingRetention(ctx)
	if err != nil {
		return fmt.Errorf("list effective recording retention: %w", err)
	}
	for _, policy := range policies {
		cutoff := j.now().UTC().AddDate(0, 0, -int(policy.RetentionDays))
		for {
			ids, err := j.repo.ListExpiredRecordings(ctx, policy.OrganizationID, cutoff, j.config.BatchSize)
			if err != nil {
				return fmt.Errorf("list expired recordings for organization %s: %w", policy.OrganizationID, err)
			}
			for _, id := range ids {
				if err := j.recordings.Delete(ctx, policy.OrganizationID, id); err != nil {
					return fmt.Errorf("delete retained recording %s: %w", id, err)
				}
			}
			if len(ids) < int(j.config.BatchSize) {
				break
			}
		}
	}
	return nil
}
