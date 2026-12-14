package subscriptions

import (
	"context"
	"errors"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/kegryn/kegryn/server/internal/billing/accounts"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/billing/wallet"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/integrations/paddle"
)

func syncSubscription(ctx context.Context, tx pgx.Tx, created bool, d Data, p plans.Plan, c *plans.Catalog) error {
	if d.Updated.IsZero() || d.Current != nil && (d.Current.Start.IsZero() || !d.Current.End.After(d.Current.Start)) {
		return ErrInvalid
	}
	var org uuid.UUID
	if created {
		var err error
		org, err = completeCheckout(ctx, tx, d)
		if err != nil {
			return err
		}
		if err = accounts.Bind(ctx, tx, org, d.Customer); err != nil {
			return err
		}
	} else {
		var err error
		org, err = owner(ctx, tx, d.ID, d.Customer)
		if err != nil {
			return err
		}
	}
	applied, err := save(ctx, tx, org, d, p)
	if err != nil || !applied || p.Code != plans.Starter || d.Status != "active" || d.Current == nil {
		return err
	}
	// Downgrades change limits immediately and retain the current grant.
	previous, err := c.Mapping(plans.Growth)
	if err != nil {
		return err
	}
	_, err = sqlc.New(tx).ChangeFundedPrice(ctx, sqlc.ChangeFundedPriceParams{
		OrganizationID: org, SubscriptionID: d.ID, PriceID: d.Items[0].Price.ID, PreviousPrice: previous.PriceID,
		PeriodEnd: pgtype.Timestamptz{Time: d.Current.End, Valid: true},
	})
	return err
}

func grant(ctx context.Context, tx pgx.Tx, d Data, p plans.Plan) error {
	if d.Status != "completed" || d.Subscription == "" {
		return ErrInvalid
	}
	org, err := owner(ctx, tx, d.Subscription, d.Customer)
	if err != nil {
		return err
	}
	sub, err := subscription(ctx, tx, d.Subscription)
	if err != nil {
		return err
	}
	if !sub.PeriodStart.Valid || !sub.PeriodEnd.Valid {
		return ErrUnbound
	}
	state, price := sub.Status, sub.PaddlePriceID
	period := Period{Start: sub.PeriodStart.Time, End: sub.PeriodEnd.Time}
	if d.Origin != "subscription_recurring" {
		linked, err := matchesCheckout(ctx, tx, org, d.ID, price)
		if err != nil {
			return err
		}
		if !linked {
			return ErrUnbound
		}
	}
	if d.Paid != nil {
		if d.Paid.End.Before(period.End) {
			return nil
		}
		if !d.Paid.Start.Equal(period.Start) || !d.Paid.End.Equal(period.End) {
			return ErrUnbound
		}
	} else if d.Origin == "subscription_recurring" || d.Updated.Before(period.Start) || !d.Updated.Before(period.End) {
		return ErrInvalid
	}
	if state != "active" || price != d.Items[0].Price.ID {
		return ErrUnbound
	}
	total, err := strconv.ParseInt(d.Details.Totals.Total, 10, 64)
	if err != nil || total <= 0 || d.Currency != "USD" {
		return ErrInvalid
	}
	return wallet.Grant(ctx, tx, wallet.MonthlyGrant{
		CustomerID: d.Customer, TotalCents: total,
		OrganizationID: org,
		TransactionID:  d.ID,
		SubscriptionID: d.Subscription,
		PriceID:        price,
		Start:          period.Start,
		End:            period.End,
		AmountMicros:   p.MonthlyCreditMicros,
	})
}

type Service struct {
	q       *sqlc.Queries
	client  *paddle.Client
	catalog *plans.Catalog
}

func NewService(db sqlc.DBTX, client *paddle.Client, catalog *plans.Catalog) *Service {
	return &Service{q: sqlc.New(db), client: client, catalog: catalog}
}

// Paddle accepts commands. Only signed events change local access or money.
func (s *Service) Change(ctx context.Context, org uuid.UUID, r ChangeRequest) error {
	sub, err := s.q.GetCurrentBillingSubscription(ctx, sqlc.GetCurrentBillingSubscriptionParams{OrganizationID: org})
	if err != nil {
		return err
	}
	if sub.ScheduledAction != nil || sub.PlanCode == string(plans.Enterprise) {
		return ErrConflict
	}
	id := sub.PaddleSubscriptionID
	if r.Action == "change_plan" {
		m, err := s.catalog.Mapping(r.Plan)
		if err != nil {
			return ErrInvalid
		}
		if sub.Status != "active" || sub.PaddlePriceID == m.PriceID {
			return ErrConflict
		}
		return s.client.ChangePrice(ctx, id, m.PriceID, r.Plan == plans.Growth)
	}
	if r.Plan != "" {
		return ErrInvalid
	}
	switch r.Action {
	case "resume":
		if sub.Status != "paused" {
			return ErrConflict
		}
	case "pause", "cancel":
		if sub.Status != "active" {
			return ErrConflict
		}
	default:
		return ErrInvalid
	}
	return s.client.Schedule(ctx, id, r.Action)
}

func (s *Service) Current(ctx context.Context, org uuid.UUID) (map[string]any, error) {
	row, err := s.q.GetCurrentBillingSubscription(ctx, sqlc.GetCurrentBillingSubscriptionParams{OrganizationID: org})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"plan":                row.PlanCode,
		"status":              row.Status,
		"period_start":        row.PeriodStart,
		"period_end":          row.PeriodEnd,
		"scheduled_action":    row.ScheduledAction,
		"scheduled_at":        row.ScheduledAt,
		"failed_period_start": row.FailedPeriodStart,
	}, nil
}

func (s *Service) Portal(ctx context.Context, org uuid.UUID) (string, error) {
	account, err := s.q.GetBillingAccount(ctx, sqlc.GetBillingAccountParams{OrganizationID: org})
	if errors.Is(err, pgx.ErrNoRows) || err == nil && account.PaddleCustomerID == nil {
		return "", ErrConflict
	}
	if err != nil {
		return "", err
	}
	link, err := s.client.Portal(ctx, *account.PaddleCustomerID)
	if err != nil {
		return "", errors.Join(ErrPortal, err)
	}
	return link, nil
}
