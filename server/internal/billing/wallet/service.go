package wallet

import (
	"math"

	"github.com/kegryn/kegryn/server/internal/billing/plans"
)

// CostMicros quotes public rates. Contract-specific rates require separate pricing.
func (u Usage) CostMicros() (int64, error) {
	if u.RuntimeSeconds < 0 || u.AuthorizationTokens < 0 || u.RuntimeSeconds > math.MaxInt64/plans.RuntimeSecondMicros {
		return 0, ErrInvalidUsage
	}
	runtime := u.RuntimeSeconds * plans.RuntimeSecondMicros
	if u.AuthorizationTokens > (math.MaxInt64-runtime)/plans.AuthorizationTokenMicros {
		return 0, ErrInvalidUsage
	}
	return runtime + u.AuthorizationTokens*plans.AuthorizationTokenMicros, nil
}

func (b Balance) Split(amount int64) (int64, int64, error) {
	if amount <= 0 || b.MonthlyMicros < 0 || b.PrepaidMicros < 0 {
		return 0, 0, ErrFunds
	}
	monthly := min(amount, b.MonthlyMicros)
	if amount-monthly > b.PrepaidMicros {
		return 0, 0, ErrFunds
	}
	return monthly, amount - monthly, nil
}
