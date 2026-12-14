package admission

import (
	"context"

	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

func ReleaseExpired(ctx context.Context, db sqlc.DBTX) error {
	return sqlc.New(db).ReleaseExpiredBillingReservations(ctx)
}
