package authentication

import (
	"context"
	"time"

	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/identity/session"
	"github.com/ulule/limiter/v3"
)

func (s Service) checkBudget(ctx context.Context, q *sqlc.Queries, token string, cmd Command) error {
	class, limit := cmd.Action, int64(10)
	switch class {
	case "otp", "recover", "resend":
		class, limit = "send", 5
	case "authenticate", "verify":
	default:
		return nil
	}
	flow, err := q.GetActiveAuthFlow(ctx, sqlc.GetActiveAuthFlowParams{TokenHash: session.Digest(token)})
	if err != nil || flow.Identifier == nil || cmd.Version != flow.Version {
		return ErrDenied
	}
	rate := limiter.Rate{Period: 10 * time.Minute, Limit: limit}
	key := "identity:" + class + ":" + session.Digest(*flow.Identifier)
	budget, err := limiter.New(s.Store, rate).Get(ctx, key)
	if err != nil || budget.Reached {
		return ErrLimited
	}
	return nil
}
