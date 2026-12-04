package calls

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/leamout/leamout/server/internal/database/pgconv"
	"github.com/leamout/leamout/server/internal/database/sqlc"
	"github.com/leamout/leamout/server/internal/platform/outbox"
)

type Repository struct {
	db      *pgxpool.Pool
	queries *sqlc.Queries
}

type LifecycleSnapshot = sqlc.GetCallLifecycleSnapshotRow

func NewRepository(queries *sqlc.Queries, db *pgxpool.Pool) *Repository {
	if queries == nil {
		panic("calls: queries are required")
	}
	if db == nil {
		panic("calls: database is required")
	}
	return &Repository{db: db, queries: queries}
}

func (r *Repository) Create(
	ctx context.Context,
	organizationID uuid.UUID,
	req CreateRequest,
) (sqlc.Call, error) {
	return r.mutate(ctx, "call.initiated", func(queries *sqlc.Queries) (sqlc.Call, error) {
		return queries.CreateCall(ctx, sqlc.CreateCallParams{
			OrganizationID: organizationID,
			VoiceAgentID:   req.VoiceAgentID,
			Direction:      string(req.Direction),
			State:          nil,
			FromUri:        req.FromURI,
			ToUri:          req.ToURI,
			SipCallID:      req.SIPCallID,
		})
	})
}

func (r *Repository) CreateInbound(
	ctx context.Context,
	req InboundAdmissionRequest,
) (sqlc.Call, error) {
	state := string(StateRinging)
	voiceAgentID := req.VoiceAgentID
	sipCallID := req.SIPCallID
	return r.mutate(ctx, "call.ringing", func(queries *sqlc.Queries) (sqlc.Call, error) {
		return queries.CreateCall(ctx, sqlc.CreateCallParams{
			OrganizationID: req.OrganizationID,
			VoiceAgentID:   &voiceAgentID,
			Direction:      string(DirectionInbound),
			State:          &state,
			FromUri:        req.FromURI,
			ToUri:          req.ToURI,
			SipCallID:      &sipCallID,
		})
	})
}

// BindOutboundSIPCallID records the SIP dialog identity for an outbound call.
func (r *Repository) BindOutboundSIPCallID(ctx context.Context, organizationID, callID uuid.UUID, sipCallID string) error {
	_, err := r.queries.SetOutboundCallSIPCallID(ctx, sqlc.SetOutboundCallSIPCallIDParams{
		SipCallID:      &sipCallID,
		OrganizationID: organizationID,
		ID:             callID,
	})
	return err
}

func (r *Repository) GetBySIPCallIDGlobal(
	ctx context.Context,
	sipCallID string,
) (sqlc.Call, error) {
	return r.queries.GetCallBySIPCallIDGlobal(ctx, &sipCallID)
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
	return r.queries.GetCallLifecycleSnapshot(ctx, id)
}

func (r *Repository) ListActiveForAdmissionReconciliation(
	ctx context.Context,
) ([]ActiveAdmissionCall, error) {
	rows, err := r.queries.ListActiveCallsForAdmissionReconciliation(ctx)
	if err != nil {
		return nil, err
	}

	items := make([]ActiveAdmissionCall, 0, len(rows))
	for _, row := range rows {
		if row.TrunkID == nil {
			continue
		}
		items = append(items, ActiveAdmissionCall{
			ID:             row.ID,
			OrganizationID: row.OrganizationID,
			TrunkID:        *row.TrunkID,
		})
	}
	return items, nil
}

func (r *Repository) List(
	ctx context.Context,
	organizationID uuid.UUID,
	req ListRequest,
) ([]sqlc.Call, error) {
	return r.queries.ListCalls(ctx, sqlc.ListCallsParams{
		OrganizationID: organizationID,
		State:          req.State,
		Direction:      req.Direction,
		TrunkID:        req.TrunkID,
		VoiceAgentID:   req.VoiceAgentID,
		CreatedFrom:    pgconv.NullableTimestamptz(req.CreatedFrom),
		CreatedBefore:  pgconv.NullableTimestamptz(req.CreatedBefore),
		PageOffset:     req.Offset,
		PageLimit:      req.Limit,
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
	if isTerminalState(call.State) {
		if err := queries.EnqueueCallAdmissionCleanup(ctx, sqlc.EnqueueCallAdmissionCleanupParams{
			CallID: call.ID, OrganizationID: call.OrganizationID,
		}); err != nil {
			return sqlc.Call{}, fmt.Errorf("enqueue terminal call admission cleanup: %w", err)
		}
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
	return call, nil
}

func (r *Repository) ListDueAdmissionCleanup(ctx context.Context) ([]AdmissionCleanup, error) {
	rows, err := r.queries.ListDueCallAdmissionCleanup(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]AdmissionCleanup, 0, len(rows))
	for _, row := range rows {
		result = append(result, AdmissionCleanup{CallID: row.CallID, OrganizationID: row.OrganizationID})
	}
	return result, nil
}

func (r *Repository) ListCleanupTrunks(ctx context.Context, callID uuid.UUID) ([]uuid.UUID, error) {
	rows, err := r.queries.ListCallCleanupTrunks(ctx, callID)
	if err != nil {
		return nil, err
	}

	trunks := make([]uuid.UUID, 0, len(rows))
	for _, trunkID := range rows {
		if trunkID != nil {
			trunks = append(trunks, *trunkID)
		}
	}
	return trunks, nil
}

func (r *Repository) DeferAdmissionCleanup(ctx context.Context, callID uuid.UUID) error {
	return r.queries.DeferCallAdmissionCleanup(ctx, callID)
}

func (r *Repository) FinishAdmissionCleanup(ctx context.Context, callID uuid.UUID) error {
	return r.queries.DeleteCallAdmissionCleanup(ctx, callID)
}

func (r *Repository) CountPendingAdmissionCleanup(ctx context.Context) (int64, error) {
	return r.queries.CountPendingAdmissionCleanup(ctx)
}
