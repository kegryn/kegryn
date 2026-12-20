package auditlog

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/database/pgconv"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

type Repository struct {
	queries *sqlc.Queries
}

func NewRepository(db *pgxpool.Pool) *Repository {
	if db == nil {
		panic("audit: database is required")
	}
	return &Repository{queries: sqlc.New(db)}
}

func (r *Repository) List(ctx context.Context, organizationID uuid.UUID, req ListRequest) ([]Event, error) {
	rows, err := r.queries.ListAuditEventsByOrganizationID(ctx, sqlc.ListAuditEventsByOrganizationIDParams{
		SortKey: req.SortKey,
		Search:  req.Search,

		OrganizationID: &organizationID,
		LimitCount:     req.Limit + 1,
		OffsetCount:    req.Offset,
		Action:         req.Action,
		ActorType:      req.ActorType,
		ActorID:        req.ActorID,
		TargetType:     req.TargetType,
		TargetID:       req.TargetID,
		OccurredFrom:   pgconv.NullableTimestamptz(req.From),
		OccurredBefore: pgconv.NullableTimestamptz(req.To),
	})
	if err != nil {
		return nil, err
	}

	items := make([]Event, 0, len(rows))
	for _, row := range rows {
		items = append(items, Event{
			ID:             row.ID,
			OrganizationID: organizationID,
			ActorType:      row.ActorType,
			ActorID:        *row.ActorID,
			Action:         row.Action,
			TargetType:     row.TargetType,
			TargetID:       row.TargetID,
			Metadata:       row.Metadata,
			OccurredAt:     pgconv.TimestamptzToTime(row.OccurredAt),
		})
	}
	return items, nil
}
