package email

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/database/pgconv"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

const maxAttempts = 5

type Repository struct {
	queries *sqlc.Queries
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{
		queries: sqlc.New(pool),
	}
}

func (r *Repository) Claim(ctx context.Context, lease uuid.UUID) (Delivery, error) {
	if err := r.queries.ExpireEmailDeliveries(ctx); err != nil {
		return Delivery{}, err
	}

	if err := r.queries.FailExhaustedEmailDeliveries(ctx); err != nil {
		return Delivery{}, err
	}

	row, err := r.queries.ClaimEmailDelivery(ctx, sqlc.ClaimEmailDeliveryParams{LockToken: &lease})
	if err != nil {
		return Delivery{}, err
	}

	payload := ""
	if row.EncryptedData != nil {
		payload = *row.EncryptedData
	}

	return Delivery{
		ID:        row.ID,
		To:        row.Recipient,
		Template:  row.Template,
		Payload:   payload,
		Attempts:  int(row.Attempts),
		ExpiresAt: pgconv.TimestamptzToTime(row.ExpiresAt),
	}, nil
}

func (r *Repository) Complete(ctx context.Context, id, lease uuid.UUID, messageID string) (bool, error) {
	rows, err := r.queries.CompleteEmailDelivery(ctx, sqlc.CompleteEmailDeliveryParams{
		ID:                id,
		LockToken:         &lease,
		ProviderMessageID: &messageID,
	})
	return rows == 1, err
}

func (r *Repository) Fail(
	ctx context.Context,
	d Delivery,
	lease uuid.UUID,
	code string,
	permanent bool,
) error {
	return r.queries.FailEmailDelivery(ctx, sqlc.FailEmailDeliveryParams{
		ID:           d.ID,
		LockToken:    &lease,
		Terminal:     permanent || d.Attempts >= maxAttempts,
		ErrorCode:    &code,
		DelaySeconds: int32(1 << uint(d.Attempts)),
	})
}

// Ready checks only delivery state and expiry, independent of the originating domain.
func (r *Repository) Ready(ctx context.Context, id, lease uuid.UUID) (bool, error) {
	return r.queries.IsEmailDeliveryReady(ctx, sqlc.IsEmailDeliveryReadyParams{
		ID:        id,
		LockToken: &lease,
	})
}
