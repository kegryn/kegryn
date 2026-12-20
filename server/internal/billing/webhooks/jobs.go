package webhooks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	sdk "github.com/PaddleHQ/paddle-go-sdk/v6"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/billing/automation"
	"github.com/kegryn/kegryn/server/internal/billing/subscriptions"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

func (s *Service) RunRecovery(ctx context.Context, report func(error)) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for ctx.Err() == nil {
		if err := s.Recover(ctx); err != nil && ctx.Err() == nil {
			report(err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// The provider feed is authenticated with the server API key. Both delivery
// paths go through Process and share the same transaction and receipt.
func (s *Service) Recover(ctx context.Context) error {
	q := sqlc.New(s.db)
	cursor, err := q.ClaimBillingReplay(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return errors.Join(s.retry(ctx), s.events(ctx, cursor), s.verify(ctx))
}

func (s *Service) replay(ctx context.Context, e Event) error {
	if e.ID == "" || e.Type == "" {
		return subscriptions.ErrInvalid
	}
	if err := s.Process(ctx, e); err != nil {
		// Keep only the typed billing fields, never the raw provider payload.
		data, marshalErr := json.Marshal(e)
		if marshalErr != nil {
			return marshalErr
		}
		return sqlc.New(s.db).DeferBillingEvent(ctx, sqlc.DeferBillingEventParams{
			EventID:   e.ID,
			EventType: e.Type,
			Payload:   data,
		})
	}
	return nil
}

func (s *Service) retry(ctx context.Context) error {
	rows, err := sqlc.New(s.db).PendingBillingEvents(ctx)
	if err != nil {
		return err
	}
	for _, raw := range rows {
		var e Event
		if err = json.Unmarshal(raw, &e); err != nil {
			return err
		}
		if err = s.replay(ctx, e); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) events(ctx context.Context, cursor string) error {
	order := sdk.OrderByIDAsc
	size := 100
	req := &sdk.ListEventsRequest{
		PerPage: &size,
		OrderBy: &order,
		EventType: []sdk.EventTypeName{
			"transaction.completed",
			"transaction.canceled",
			"transaction.payment_failed",
			"transaction.past_due",
			"subscription.created",
			"subscription.activated",
			"subscription.updated",
			"subscription.canceled",
			"subscription.paused",
			"subscription.resumed",
			"subscription.past_due",
			"subscription.trialing",
			"adjustment.created",
			"adjustment.updated",
		},
	}
	if cursor != "" {
		req.After = &cursor
	}
	events, err := s.client.ListEvents(ctx, req)
	if err != nil {
		return err
	}
	count := 0
	return events.Iter(ctx, func(raw sdk.Event) (bool, error) {
		buf, err := json.Marshal(raw)
		if err != nil {
			return false, err
		}
		var e Event
		if err = json.Unmarshal(buf, &e); err != nil {
			return false, err
		}
		if err = s.replay(ctx, e); err != nil {
			return false, err
		}
		n, err := sqlc.New(s.db).AdvanceBillingReplay(ctx, sqlc.AdvanceBillingReplayParams{
			PreviousID: cursor,
			NextID:     e.ID,
		})
		cursor = e.ID
		count++
		return n == 1 && count < 500, err
	})
}

func (s *Service) transaction(ctx context.Context, id string) (subscriptions.Data, error) {
	var d subscriptions.Data
	t, err := s.client.GetTransaction(ctx, &sdk.GetTransactionRequest{TransactionID: id})
	if err != nil {
		return d, err
	}
	if t == nil || t.ID != id {
		return d, subscriptions.ErrInvalid
	}
	raw, err := json.Marshal(t)
	if err != nil {
		return d, err
	}
	err = json.Unmarshal(raw, &d)
	return d, err
}

func (s *Service) verify(ctx context.Context) error {
	q := sqlc.New(s.db)
	funds, err := q.BillingFundingToVerify(ctx)
	if err != nil {
		return err
	}
	var failures []error
	for _, f := range funds {
		d, err := s.transaction(ctx, f.TransactionID)
		if err != nil {
			delayErr := q.DelayBillingVerification(
				ctx,
				sqlc.DelayBillingVerificationParams{TransactionID: f.TransactionID},
			)
			failures = append(failures, errors.Join(err, delayErr))
			continue
		}
		mismatch := d.Status != "completed" || d.Currency != "USD" || d.Customer != f.CustomerID ||
			d.Details.Totals.Total != strconv.FormatInt(
				f.TotalCents,
				10,
			) || d.Subscription != f.ExpectedSubscription
		err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
			q := sqlc.New(tx)
			locked, err := q.LockBillingFunding(
				ctx,
				sqlc.LockBillingFundingParams{TransactionID: f.TransactionID},
			)
			if err != nil {
				return err
			}
			if mismatch && !locked.PaymentMismatch {
				if err = automation.Notify(
					ctx,
					q,
					f.OrganizationID,
					"payment_mismatch",
					f.GrantedMicros,
				); err != nil {
					return err
				}
			}
			return q.VerifyBillingFunding(ctx, sqlc.VerifyBillingFundingParams{
				TransactionID:   f.TransactionID,
				PaymentMismatch: mismatch,
			})
		})
		if err != nil {
			failures = append(failures, err)
		}
	}
	ids, err := q.BillingTopupsToVerify(ctx)
	if err != nil {
		return err
	}
	for _, id := range ids {
		d, err := s.transaction(ctx, id)
		if err == nil && d.Status == "completed" {
			if d.Subscription != "" {
				err = subscriptions.ErrInvalid
			} else {
				err = s.Process(ctx, Event{
					ID:   "reconcile:" + id,
					Type: "transaction.completed",
					Data: d,
				})
			}
		}
		if err != nil {
			delayErr := q.VerifyBillingTopup(ctx, sqlc.VerifyBillingTopupParams{TransactionID: id})
			failures = append(failures, errors.Join(fmt.Errorf("verify checkout: %w", err), delayErr))
			continue
		}
		if err = q.VerifyBillingTopup(ctx, sqlc.VerifyBillingTopupParams{
			TransactionID: id,
			Canceled:      d.Status == "canceled",
		}); err != nil {
			return err
		}
	}
	return errors.Join(failures...)
}
