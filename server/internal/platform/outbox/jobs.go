package outbox

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

var ErrInvalidWorkerConfig = errors.New("outbox: invalid worker configuration")

type WorkerConfig struct {
	WorkerID      string
	BatchSize     int32
	PollInterval  time.Duration
	LeaseDuration time.Duration
	MaxAttempts   int32
	RetryBase     time.Duration
	RetryMax      time.Duration
}

type Worker struct {
	queries   *sqlc.Queries
	publisher MessagePublisher
	config    WorkerConfig
}

func NewWorker(queries *sqlc.Queries, publisher MessagePublisher, config WorkerConfig) (*Worker, error) {
	if queries == nil || publisher == nil {
		return nil, fmt.Errorf("%w: sqlc queries and publisher are required", ErrInvalidWorkerConfig)
	}
	if strings.TrimSpace(config.WorkerID) == "" {
		return nil, fmt.Errorf("%w: worker ID is required", ErrInvalidWorkerConfig)
	}
	if config.BatchSize == 0 {
		config.BatchSize = 50
	}
	if config.PollInterval == 0 {
		config.PollInterval = time.Second
	}
	if config.LeaseDuration == 0 {
		config.LeaseDuration = 30 * time.Second
	}
	if config.MaxAttempts == 0 {
		config.MaxAttempts = 12
	}
	if config.RetryBase == 0 {
		config.RetryBase = time.Second
	}
	if config.RetryMax == 0 {
		config.RetryMax = 5 * time.Minute
	}
	if config.BatchSize < 1 || config.PollInterval <= 0 || config.LeaseDuration <= 0 ||
		config.MaxAttempts < 1 || config.RetryBase <= 0 || config.RetryMax < config.RetryBase {
		return nil, fmt.Errorf("%w: limits and durations must be positive and consistent", ErrInvalidWorkerConfig)
	}
	return &Worker{queries: queries, publisher: publisher, config: config}, nil
}

// Run polls immediately, then waits between batches. A database or lease
// persistence error stops the worker so supervision can restart it.
func (w *Worker) Run(ctx context.Context) error {
	if w == nil || w.queries == nil || w.publisher == nil {
		return ErrUnavailable
	}
	if ctx == nil {
		return fmt.Errorf("%w: context is required", ErrInvalidWorkerConfig)
	}
	ticker := time.NewTicker(w.config.PollInterval)
	defer ticker.Stop()

	for {
		if _, err := w.ProcessBatch(ctx); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

// ProcessBatch claims a bounded batch and publishes each event. A unique claim
// token is used for each batch so an expired worker cannot mutate a later
// worker's claim, even when both share the same configured worker ID.
func (w *Worker) ProcessBatch(ctx context.Context) (int, error) {
	if w == nil || w.queries == nil || w.publisher == nil {
		return 0, ErrUnavailable
	}
	if ctx == nil {
		return 0, fmt.Errorf("%w: context is required", ErrInvalidWorkerConfig)
	}
	claimID := w.config.WorkerID + ":" + uuid.NewString()
	events, err := w.queries.ClaimOutboxEvents(ctx, sqlc.ClaimOutboxEventsParams{
		LockedUntil: pgtype.Timestamptz{Time: time.Now().UTC().Add(w.config.LeaseDuration), Valid: true},
		WorkerID:    &claimID,
		BatchSize:   w.config.BatchSize,
	})
	if err != nil {
		return 0, fmt.Errorf("outbox: claim events: %w", err)
	}

	processed := 0
	for _, event := range events {
		if err := ctx.Err(); err != nil {
			return processed, err
		}
		if err := w.processEvent(ctx, claimID, event); err != nil {
			return processed, err
		}
		processed++
	}
	return processed, nil
}

func (w *Worker) processEvent(ctx context.Context, claimID string, event sqlc.OutboxEvent) error {
	err := publishEvent(ctx, w.publisher, event.Payload, event.Headers, event.Subject, event.ID.String())
	if err == nil {
		rows, updateErr := w.queries.MarkOutboxEventPublished(ctx, sqlc.MarkOutboxEventPublishedParams{
			ID: event.ID, WorkerID: &claimID,
		})
		if updateErr != nil {
			return fmt.Errorf("outbox: mark event %s published: %w", event.ID, updateErr)
		}
		if rows != 1 {
			return ErrLeaseLost
		}
		return nil
	}

	if ctx.Err() != nil {
		releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		_, releaseErr := w.queries.ReleaseOutboxEvent(releaseCtx, sqlc.ReleaseOutboxEventParams{
			ID: event.ID, WorkerID: &claimID,
		})
		if releaseErr != nil {
			return fmt.Errorf("outbox: release cancelled event %s: %w", event.ID, releaseErr)
		}
		return ctx.Err()
	}

	lastError := err.Error()
	if event.Attempts >= w.config.MaxAttempts {
		rows, updateErr := w.queries.FailOutboxEvent(ctx, sqlc.FailOutboxEventParams{
			LastError: &lastError, ID: event.ID, WorkerID: &claimID,
		})
		if updateErr != nil {
			return fmt.Errorf("outbox: fail event %s: %w", event.ID, updateErr)
		}
		if rows != 1 {
			return ErrLeaseLost
		}
		return nil
	}

	availableAt := pgtype.Timestamptz{Time: time.Now().UTC().Add(retryDelay(event.Attempts, w.config.RetryBase, w.config.RetryMax)), Valid: true}
	rows, updateErr := w.queries.RetryOutboxEvent(ctx, sqlc.RetryOutboxEventParams{
		AvailableAt: availableAt,
		LastError:   &lastError,
		ID:          event.ID,
		WorkerID:    &claimID,
	})
	if updateErr != nil {
		return fmt.Errorf("outbox: schedule retry for event %s: %w", event.ID, updateErr)
	}
	if rows != 1 {
		return ErrLeaseLost
	}
	return nil
}

func retryDelay(attempt int32, base, maximum time.Duration) time.Duration {
	if attempt <= 1 {
		return base
	}
	exponent := math.Min(float64(attempt-1), 30)
	delay := time.Duration(float64(base) * math.Pow(2, exponent))
	if delay > maximum || delay < 0 {
		return maximum
	}
	return delay
}
