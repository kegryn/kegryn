package entitlements

import (
	"context"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

func load(ctx context.Context, db sqlc.DBTX, org uuid.UUID) (State, error) {
	var s State
	err := db.QueryRow(ctx, `SELECT o.status='active' AND o.deleted_at IS NULL,coalesce(s.plan_code,'developer'),
coalesce(s.status,''),s.period_start,s.period_end,CASE WHEN b.paid_subscription_id=s.paddle_subscription_id AND b.paid_price_id=s.paddle_price_id THEN b.last_grant_end END
FROM organizations o LEFT JOIN billing_subscriptions s ON s.organization_id=o.id AND s.status<>'canceled'
LEFT JOIN billing_credit_balances b ON b.organization_id=o.id WHERE o.id=$1`, org).Scan(&s.Enabled, &s.Code, &s.Status, &s.Start, &s.End, &s.PaidUntil)
	return s, err
}
