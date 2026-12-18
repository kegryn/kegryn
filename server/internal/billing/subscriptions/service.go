package subscriptions

import (
	"context"
	"errors"
	"math/big"
	"regexp"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/kegryn/kegryn/server/internal/billing/accounts"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/billing/wallet"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/integrations/paddle"
	"github.com/kegryn/kegryn/server/internal/platform/email"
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

// Paddle computes the commercial charge. Apply its positive item's
// proration rate to the difference between monthly credit allowances.
func upgrade(ctx context.Context, tx pgx.Tx, c *plans.Catalog, d Data) error {
	if d.Subscription == "" || d.ID == "" || d.Status != "completed" || d.Currency != "USD" {
		return ErrInvalid
	}
	if d.Details.Totals.Total == "0" {
		return nil
	}
	org, err := owner(ctx, tx, d.Subscription, d.Customer)
	if err != nil {
		return err
	}
	q := sqlc.New(tx)
	_, err = q.LockBillingFunding(ctx, sqlc.LockBillingFundingParams{TransactionID: d.ID})
	if err == nil {
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	sub, err := subscription(ctx, tx, d.Subscription)
	if err != nil {
		return err
	}
	growth, err := c.Mapping(plans.Growth)
	if err != nil {
		return err
	}
	starter, err := c.Mapping(plans.Starter)
	if err != nil {
		return err
	}
	if sub.Status != "active" || sub.PaddlePriceID != growth.PriceID || !sub.PeriodEnd.Valid {
		return ErrUnbound
	}
	var positive *Item
	for i := range d.Items {
		item := &d.Items[i]
		if item.Price.ID == starter.PriceID && item.Price.Product == starter.ProductID {
			continue
		}
		if item.Price.ID != growth.PriceID || item.Price.Product != growth.ProductID || item.Quantity != 1 ||
			positive != nil {
			return ErrInvalid
		}
		positive = item
	}
	if positive == nil || positive.Proration == nil {
		return ErrInvalid
	}
	pr := positive.Proration
	if !pr.Period.End.Equal(sub.PeriodEnd.Time) || pr.Period.Start.Before(sub.PeriodStart.Time) ||
		!pr.Period.Start.Before(pr.Period.End) {
		return ErrUnbound
	}
	if !pr.Period.End.After(time.Now()) {
		return nil
	}
	total, err := strconv.ParseInt(d.Details.Totals.Total, 10, 64)
	if err != nil || total <= 0 {
		return ErrInvalid
	}
	amount, err := proratedCredits(pr.Rate)
	if err != nil {
		return err
	}
	n, err := q.ChangeFundedPrice(ctx, sqlc.ChangeFundedPriceParams{
		OrganizationID: org,
		SubscriptionID: d.Subscription,
		PreviousPrice:  starter.PriceID,
		PriceID:        growth.PriceID,
		PeriodEnd:      sub.PeriodEnd,
	})
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrUnbound
	}
	if err = wallet.RecordFunding(ctx, tx, wallet.MonthlyGrant{
		OrganizationID: org, TransactionID: d.ID, SubscriptionID: d.Subscription, CustomerID: d.Customer,
		IsUpgrade: true, TotalCents: total, AmountMicros: amount, End: sub.PeriodEnd.Time,
	}); err != nil {
		return err
	}
	if err = wallet.Post(ctx, tx, org, "monthly", "grant", "transaction:"+d.ID, amount); err != nil {
		return err
	}
	return wallet.ReturnCredits(ctx, tx, org, amount, 0)
}

var decimalRate = regexp.MustCompile(`^(0|1)([.][0-9]{1,32})?$`)

func proratedCredits(raw string) (int64, error) {
	if !decimalRate.MatchString(raw) {
		return 0, ErrInvalid
	}
	rate, ok := new(big.Rat).SetString(raw)
	if !ok || rate.Sign() <= 0 || rate.Cmp(big.NewRat(1, 1)) > 0 {
		return 0, ErrInvalid
	}
	growth, _ := plans.Lookup(plans.Growth)
	starter, _ := plans.Lookup(plans.Starter)
	rate.Mul(rate, big.NewRat(growth.MonthlyCreditMicros-starter.MonthlyCreditMicros, 1))
	amount := new(big.Int).Quo(rate.Num(), rate.Denom()).Int64()
	if amount == 0 {
		return 0, ErrInvalid
	}
	return amount, nil
}

func queuePaymentFailureEmail(ctx context.Context, tx pgx.Tx, org uuid.UUID, emails *email.Service) error {
	if emails == nil {
		return nil
	}
	recipients, err := sqlc.New(tx).ListEmailRecipients(ctx, sqlc.ListEmailRecipientsParams{
		OrganizationID: org,
		OwnerOnly:      true,
	})
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	for _, recipient := range recipients {
		if _, err := emails.QueueTx(ctx, tx, email.Request{
			To:       recipient.Email,
			Subject:  "Your subscription payment failed",
			Template: email.TemplatePaymentFailed,
			Data: email.Data{
				Organization: recipient.Organization,
				DetectedAt:   &now,
				ConsoleURL:   emails.ConsoleURL(),
			},
		}); err != nil {
			return err
		}
	}
	return nil
}
