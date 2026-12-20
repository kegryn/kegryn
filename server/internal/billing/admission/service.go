package admission

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/billing/usage"
	"github.com/kegryn/kegryn/server/internal/billing/wallet"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

// Cover the entire worker lease, including transient control-plane outages.
const leaseSeconds = 30

// Transition runs in the session transaction, including rejection and recovery.
func Transition(ctx context.Context, tx pgx.Tx, s sqlc.RuntimeSession, ownerGeneration int64) error {
	switch s.State {
	case "starting":
		if err := commitRuntime(ctx, sqlc.New(tx), s); err != nil {
			return err
		}
		return reserve(ctx, tx, s, 0)
	case "active":
		return Renew(ctx, tx, s)
	case "pending":
		if s.Generation == 1 {
			return nil
		}
	default:
		if !s.EndedAt.Valid {
			return nil
		}
	}
	// Fencing advances the stored generation before releasing the old hold.
	s.Generation = ownerGeneration
	return settle(ctx, tx, s, true)
}

func Renew(ctx context.Context, tx pgx.Tx, s sqlc.RuntimeSession) error {
	live, err := sqlc.New(tx).TrafficLive(ctx, sqlc.TrafficLiveParams{
		OrganizationID: s.OrganizationID,
		CallID:         s.CallID,
	})
	if err != nil {
		return err
	}
	if !live {
		return wallet.ErrFunds
	}
	return settle(ctx, tx, s, false)
}

func settle(ctx context.Context, tx pgx.Tx, s sqlc.RuntimeSession, final bool) error {
	q := sqlc.New(tx)
	h, err := q.TakeBillingReservation(ctx, sqlc.TakeBillingReservationParams{
		OrganizationID: s.OrganizationID,
		CallID:         s.CallID,
		SessionID:      s.ID,
		Generation:     s.Generation,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		if final {
			return nil
		}
		return wallet.ErrFunds
	}
	if err != nil {
		return err
	}
	b, err := q.LockBillingWallet(ctx, sqlc.LockBillingWalletParams{OrganizationID: s.OrganizationID})
	if err != nil {
		return err
	}
	now, err := q.GetBillingClock(ctx)
	if err != nil {
		return err
	}
	end := now.Time
	if final && s.EndedAt.Valid {
		end = s.EndedAt.Time
		stopped, err := q.GetBillingCallEnd(ctx, sqlc.GetBillingCallEndParams{
			OrganizationID: s.OrganizationID,
			ID:             s.CallID,
		})
		if err != nil {
			return err
		}
		if stopped.Valid && stopped.Time.Before(end) {
			end = stopped.Time
		}
	}
	if end.After(h.ExpiresAt.Time) {
		if !final {
			return wallet.ErrFunds
		}
		end = h.ExpiresAt.Time
	}
	// Round once from the original start, never once per heartbeat.
	seconds := h.ChargedSeconds
	if s.StartedAt.Valid {
		elapsed := end.Sub(s.StartedAt.Time)
		if final {
			elapsed += time.Second - time.Nanosecond
		}
		seconds = max(seconds, int64(elapsed/time.Second))
	}
	delta := seconds - h.ChargedSeconds
	key := fmt.Sprintf("%s:%d", s.ID, seconds)
	if delta > 0 {
		cost := delta * h.UnitPriceMicros
		m := min(h.MonthlyMicros, cost)
		p := cost - m
		if p > h.PrepaidMicros {
			return wallet.ErrFunds
		}
		r := usage.Record{
			OrganizationID: s.OrganizationID,
			Source:         key,
			Meter:          "runtime_second",
			Quantity:       delta,
			Occurred:       end,
		}
		if err = usage.Post(ctx, tx, r, h.UnitPriceMicros, m, p); err != nil {
			return err
		}
		h.MonthlyMicros -= m
		h.PrepaidMicros -= p
	}
	// A concurrent grant may have replaced this allocation while it was held.
	if h.MonthlyMicros > 0 && !h.GrantEnd.Time.Equal(b.MonthlyExpiresAt.Time) {
		if err = wallet.Post(
			ctx,
			tx,
			s.OrganizationID,
			"monthly",
			"expiry",
			"escrow:"+key,
			-h.MonthlyMicros,
		); err != nil {
			return err
		}
		h.MonthlyMicros = 0
	}
	if err = wallet.ReturnCredits(ctx, tx, s.OrganizationID, h.MonthlyMicros, h.PrepaidMicros); err != nil {
		return err
	}
	if final {
		return nil
	}
	return reserve(ctx, tx, s, seconds)
}
