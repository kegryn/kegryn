package calls

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/database/pgconv"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/observability/metrics"
	"github.com/kegryn/kegryn/server/internal/platform/outbox"
)

type Repository struct {
	db      *pgxpool.Pool
	queries *sqlc.Queries
}

type LifecycleSnapshot = sqlc.GetCallLifecycleSnapshotRow

func NewRepository(db *pgxpool.Pool, queries *sqlc.Queries) *Repository {
	if queries == nil {
		panic("calls: queries are required")
	}
	if db == nil {
		panic("calls: database is required")
	}
	return &Repository{
		db:      db,
		queries: queries,
	}
}

func (r *Repository) Create(
	ctx context.Context,
	organizationID uuid.UUID,
	req CreateRequest,
) (sqlc.Call, error) {
	return r.mutate(ctx, "call.initiated", func(queries *sqlc.Queries) (sqlc.Call, error) {
		return queries.CreateCall(ctx, sqlc.CreateCallParams{
			OrganizationID: organizationID,
			Direction:      string(req.Direction),
			State:          nil,
			FromUri:        req.FromURI,
			ToUri:          req.ToURI,
			SipCallID:      req.SIPCallID,
		})
	})
}

// BindOutboundSIPCallID records the SIP dialog identity for an outbound call.
func (r *Repository) BindOutboundSIPCallID(
	ctx context.Context,
	organizationID, callID uuid.UUID,
	sipCallID string,
) error {
	_, err := r.queries.SetOutboundCallSIPCallID(ctx, sqlc.SetOutboundCallSIPCallIDParams{
		SipCallID:      &sipCallID,
		OrganizationID: organizationID,
		ID:             callID,
	})
	return err
}

func (r *Repository) Get(
	ctx context.Context,
	organizationID, id uuid.UUID,
) (sqlc.Call, error) {
	return r.queries.GetCall(ctx, sqlc.GetCallParams{
		OrganizationID: organizationID,
		ID:             id,
	})
}

func (r *Repository) GetLifecycleSnapshot(
	ctx context.Context,
	id uuid.UUID,
) (LifecycleSnapshot, error) {
	return r.queries.GetCallLifecycleSnapshot(ctx, sqlc.GetCallLifecycleSnapshotParams{ID: id})
}

func (r *Repository) List(
	ctx context.Context,
	organizationID uuid.UUID,
	req ListRequest,
	window time.Duration,
) ([]sqlc.Call, error) {
	var cutoff *time.Time
	if window > 0 {
		v := time.Now().Add(-window)
		cutoff = &v
	}
	return r.queries.ListCalls(ctx, sqlc.ListCallsParams{
		SortKey: req.SortKey,

		LogCutoff:      pgconv.NullableTimestamptz(cutoff),
		OrganizationID: organizationID,
		State:          req.State,
		Direction:      req.Direction,
		TrunkID:        req.TrunkID,
		CreatedFrom:    pgconv.NullableTimestamptz(req.From),
		CreatedBefore:  pgconv.NullableTimestamptz(req.To),
		PageOffset:     req.Offset,
		PageLimit:      req.Limit + 1,
	})
}

func (r *Repository) SetRouteAttribution(
	ctx context.Context,
	organizationID, id uuid.UUID,
	route RouteAttribution,
) (sqlc.Call, error) {
	return r.queries.SetCallRouteAttribution(
		ctx,
		sqlc.SetCallRouteAttributionParams{
			TrunkID:         route.TrunkID,
			TrunkEndpointID: route.TrunkEndpointID,
			OrganizationID:  organizationID,
			ID:              id,
		},
	)
}

func (r *Repository) MarkRinging(ctx context.Context, organizationID, id uuid.UUID) (sqlc.Call, error) {
	return r.mutate(ctx, "call.ringing", func(queries *sqlc.Queries) (sqlc.Call, error) {
		return queries.MarkCallRinging(ctx, sqlc.MarkCallRingingParams{
			OrganizationID: organizationID,
			ID:             id,
		})
	})
}

func (r *Repository) MarkAnswered(ctx context.Context, organizationID, id uuid.UUID) (sqlc.Call, error) {
	return r.mutate(ctx, "call.answered", func(queries *sqlc.Queries) (sqlc.Call, error) {
		return queries.MarkCallAnswered(ctx, sqlc.MarkCallAnsweredParams{
			OrganizationID: organizationID,
			ID:             id,
		})
	})
}

func (r *Repository) MarkActive(ctx context.Context, organizationID, id uuid.UUID) (sqlc.Call, error) {
	return r.mutate(ctx, "call.active", func(queries *sqlc.Queries) (sqlc.Call, error) {
		return queries.MarkCallActive(ctx, sqlc.MarkCallActiveParams{
			OrganizationID: organizationID,
			ID:             id,
		})
	})
}

func (r *Repository) MarkHeld(ctx context.Context, organizationID, id uuid.UUID) (sqlc.Call, error) {
	return r.mutate(ctx, "call.held", func(queries *sqlc.Queries) (sqlc.Call, error) {
		return queries.MarkCallHeld(ctx, sqlc.MarkCallHeldParams{
			OrganizationID: organizationID,
			ID:             id,
		})
	})
}

func (r *Repository) MarkResumed(ctx context.Context, organizationID, id uuid.UUID) (sqlc.Call, error) {
	return r.mutate(ctx, "call.resumed", func(queries *sqlc.Queries) (sqlc.Call, error) {
		return queries.MarkCallResumed(ctx, sqlc.MarkCallResumedParams{
			OrganizationID: organizationID,
			ID:             id,
		})
	})
}

func (r *Repository) MarkCompleted(
	ctx context.Context,
	organizationID, id uuid.UUID,
	reason *string,
) (sqlc.Call, error) {
	return r.mutate(ctx, "call.completed", func(queries *sqlc.Queries) (sqlc.Call, error) {
		return queries.MarkCallCompleted(ctx, sqlc.MarkCallCompletedParams{
			HangupReason:   reason,
			OrganizationID: organizationID,
			ID:             id,
		})
	})
}

func (r *Repository) MarkFailed(
	ctx context.Context,
	organizationID, id uuid.UUID,
	reason *string,
) (sqlc.Call, error) {
	return r.mutate(ctx, "call.failed", func(queries *sqlc.Queries) (sqlc.Call, error) {
		return queries.MarkCallFailed(ctx, sqlc.MarkCallFailedParams{
			HangupReason:   reason,
			OrganizationID: organizationID,
			ID:             id,
		})
	})
}

func (r *Repository) MarkCancelled(
	ctx context.Context,
	organizationID, id uuid.UUID,
	reason *string,
) (sqlc.Call, error) {
	return r.mutate(ctx, "call.cancelled", func(queries *sqlc.Queries) (sqlc.Call, error) {
		return queries.MarkCallCancelled(ctx, sqlc.MarkCallCancelledParams{
			HangupReason:   reason,
			OrganizationID: organizationID,
			ID:             id,
		})
	})
}

type callMutation func(*sqlc.Queries) (sqlc.Call, error)

// mutate commits the call state and its corresponding outbox event atomically.
// Failed or replayed lifecycle transitions do not emit duplicate events.
func (r *Repository) mutate(
	ctx context.Context,
	eventType string,
	mutation callMutation,
) (sqlc.Call, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return sqlc.Call{}, fmt.Errorf("begin call transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	queries := r.queries.WithTx(tx)
	call, err := mutation(queries)
	if err != nil {
		return sqlc.Call{}, err
	}

	occurredAt := time.Now().UTC()
	if _, err := outbox.NewRepository(queries).Insert(ctx, outbox.Event{
		Subject:       eventType,
		AggregateType: "call",
		AggregateID:   call.ID,
		Payload: map[string]any{
			"event_type":      eventType,
			"organization_id": call.OrganizationID,
			"call_id":         call.ID,
			"resource":        callResponse(call),
			"occurred_at":     occurredAt,
		},
		Headers: map[string]string{
			"event_type":      eventType,
			"organization_id": call.OrganizationID.String(),
			"schema_version":  "1",
		},
	}); err != nil {
		return sqlc.Call{}, fmt.Errorf("insert call outbox event: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return sqlc.Call{}, fmt.Errorf("commit call transaction: %w", err)
	}
	// Only committed transitions count. Replayed events never reach this point.
	metrics.CallTransition(ctx, eventType, call.CreatedAt.Time, call.AnsweredAt.Time, call.EndedAt.Time)
	return call, nil
}
