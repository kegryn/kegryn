package numbers

import (
	"context"

	"github.com/kegryn/kegryn/server/internal/database/pgconv"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

type Repository struct {
	queries *sqlc.Queries
}

func NewRepository(queries *sqlc.Queries) *Repository {
	return &Repository{queries: queries}
}

func (r *Repository) Create(
	ctx context.Context,
	organizationID uuid.UUID,
	req CreateRequest,
) (sqlc.PhoneNumber, error) {
	return r.queries.CreateBYOCPhoneNumber(
		ctx,
		sqlc.CreateBYOCPhoneNumberParams{
			OrganizationID: organizationID,
			Number:         req.Number,
			CountryCode:    req.CountryCode,
			TrunkID:        req.TrunkID,
			VoiceEnabled:   req.VoiceEnabled,
		},
	)
}

func (r *Repository) List(
	ctx context.Context,
	organizationID uuid.UUID,
	req ListRequest,
) ([]sqlc.PhoneNumber, error) {
	return r.queries.ListPhoneNumbersByOrganizationID(ctx, sqlc.ListPhoneNumbersByOrganizationIDParams{
		SortKey:    req.SortKey,
		Search:     req.Search,
		PageLimit:  req.Limit + 1,
		PageOffset: req.Offset,
		DateFrom:   pgconv.NullableTimestamptz(req.From),
		DateTo:     pgconv.NullableTimestamptz(req.To),

		OrganizationID: organizationID,
		Status:         req.Status,
		CountryCode:    req.CountryCode,
		TrunkID:        req.TrunkID,
		VoiceEnabled:   req.VoiceEnabled,
	})
}

func (r *Repository) Get(
	ctx context.Context,
	organizationID, id uuid.UUID,
) (sqlc.PhoneNumber, error) {
	return r.queries.GetPhoneNumberByID(
		ctx,
		sqlc.GetPhoneNumberByIDParams{
			ID:             id,
			OrganizationID: organizationID,
		},
	)
}

func (r *Repository) Update(
	ctx context.Context,
	organizationID, id uuid.UUID,
	req UpdateRequest,
) (sqlc.PhoneNumber, error) {
	return r.queries.UpdatePhoneNumber(
		ctx,
		sqlc.UpdatePhoneNumberParams{
			ID:             id,
			OrganizationID: organizationID,
			VoiceEnabled:   req.VoiceEnabled,
		},
	)
}

func (r *Repository) SetTrunk(
	ctx context.Context,
	organizationID, id, trunkID uuid.UUID,
) (sqlc.PhoneNumber, error) {
	return r.queries.SetBYOCPhoneNumberTrunk(
		ctx,
		sqlc.SetBYOCPhoneNumberTrunkParams{
			ID:             id,
			OrganizationID: organizationID,
			TrunkID:        &trunkID,
		},
	)
}

func (r *Repository) Release(
	ctx context.Context,
	organizationID, id uuid.UUID,
) (sqlc.PhoneNumber, error) {
	return r.queries.ReleaseBYOCPhoneNumber(
		ctx,
		sqlc.ReleaseBYOCPhoneNumberParams{
			ID:             id,
			OrganizationID: organizationID,
		},
	)
}

func (r *Repository) GetAgent(ctx context.Context, org, id uuid.UUID) (sqlc.AgentBinding, error) {
	return r.queries.GetVoiceRoute(ctx, sqlc.GetVoiceRouteParams{
		OrganizationID: org,
		PhoneNumberID:  id,
	})
}

func (r *Repository) SetAgent(ctx context.Context, org, id, agentID uuid.UUID) (sqlc.AgentBinding, error) {
	return r.queries.SetVoiceRoute(ctx, sqlc.SetVoiceRouteParams{
		OrganizationID: org,
		PhoneNumberID:  id,
		AgentID:        agentID,
	})
}

func (r *Repository) RemoveAgent(ctx context.Context, org, id uuid.UUID) error {
	_, err := r.queries.RemoveVoiceRoute(ctx, sqlc.RemoveVoiceRouteParams{
		OrganizationID: org,
		PhoneNumberID:  id,
	})
	return err
}
