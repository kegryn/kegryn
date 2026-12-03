package outbox

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

const (
	batchSize     int32         = 50
	pollInterval                = time.Second
	leaseDuration               = 30 * time.Second
	maxAttempts   int32         = 12
	retryBase                   = time.Second
	retryMax                    = 5 * time.Minute
)

type Worker struct {
	queries   *sqlc.Queries
	jetstream jetstream.JetStream
}

func NewWorker(queries *sqlc.Queries, js jetstream.JetStream) (*Worker, error) {
	if queries == nil || js == nil {
		return nil, fmt.Errorf("%w: sqlc queries and JetStream are required", ErrUnavailable)
	}

	return &Worker{
		queries:   queries,
		jetstream: js,
	}, nil
}

// Run polls immediately, then waits between batches. A database or lease
// persistence error stops the worker so supervision can restart it.
func (w *Worker) Run(ctx context.Context) error {
	if w == nil || w.queries == nil || w.jetstream == nil {
		return ErrUnavailable
	}
	if ctx == nil {
		return errors.New("outbox: context is required")
	}
	ticker := time.NewTicker(pollInterval)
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
// token prevents an expired worker from mutating a later worker's claim.
func (w *Worker) ProcessBatch(ctx context.Context) (int, error) {
	if w == nil || w.queries == nil || w.jetstream == nil {
		return 0, ErrUnavailable
	}
	if ctx == nil {
		return 0, errors.New("outbox: context is required")
	}
	claimID := uuid.NewString()
	events, err := w.queries.ClaimOutboxEvents(ctx, sqlc.ClaimOutboxEventsParams{
		LockedUntil: pgtype.Timestamptz{
			Time:  time.Now().UTC().Add(leaseDuration),
			Valid: true,
		},
		WorkerID:    &claimID,
		BatchSize:   batchSize,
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

func (w *Worker) processEvent(
	ctx context.Context,
	claimID string,
	event sqlc.OutboxEvent,
) error {
	if err := publishEvent(
		ctx,
		w.jetstream,
		event.Payload,
		event.Headers,
		event.Subject,
		event.ID.String(),
	); err != nil {
		if ctx.Err() != nil {
			releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
			defer cancel()
			_, releaseErr := w.queries.ReleaseOutboxEvent(releaseCtx, sqlc.ReleaseOutboxEventParams{
				ID:       event.ID,
				WorkerID: &claimID,
			})
			if releaseErr != nil {
				return fmt.Errorf("outbox: release cancelled event %s: %w", event.ID, releaseErr)
			}
			return ctx.Err()
		}

		lastError := err.Error()
		if event.Attempts >= maxAttempts {
			rows, updateErr := w.queries.FailOutboxEvent(ctx, sqlc.FailOutboxEventParams{
				LastError: &lastError,
				ID:        event.ID,
				WorkerID:  &claimID,
			})
			if updateErr != nil {
				return fmt.Errorf("outbox: fail event %s: %w", event.ID, updateErr)
			}
			if rows != 1 {
				return ErrLeaseLost
			}
			return nil
		}

		availableAt := pgtype.Timestamptz{
			Time: time.Now().UTC().Add(retryDelay(event.Attempts, retryBase, retryMax)),
			Valid: true,
		}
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

	rows, err := w.queries.MarkOutboxEventPublished(ctx, sqlc.MarkOutboxEventPublishedParams{
		ID:       event.ID,
		WorkerID: &claimID,
	})
	if err != nil {
		return fmt.Errorf("outbox: mark event %s published: %w", event.ID, err)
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
