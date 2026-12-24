package subscriptions

import (
	"context"
	"errors"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/billing/accounts"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/billing/wallet"
	"github.com/kegryn/kegryn/server/internal/database/pgconv"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/integrations/paddle"
	"github.com/kegryn/kegryn/server/internal/platform/email"
)

func syncSubscription(
	ctx context.Context,
	tx pgx.Tx,
	created bool,
	d Data,
	p plans.Plan,
) error {
	if d.Updated.IsZero() ||
		d.Current != nil && (d.Current.Start.IsZero() || !d.Current.End.After(d.Current.Start)) {
		return ErrInvalid
	}
	var org uuid.UUID
	var previous sqlc.BillingSubscription
	hasPrevious := false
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
		previous, err = subscription(ctx, tx, d.ID)
		if err != nil {
			return err
		}
		hasPrevious = true
	}
	applied, err := save(ctx, tx, org, d, p)
	if err != nil || !applied {
		return err
	}
	if !hasPrevious || p.Code != plans.Core || previous.PaddlePriceID == d.Items[0].Price.ID ||
		d.Current == nil {
		return nil
	}
	// Downgrades keep the current grant attached to the new price while
	// preserving the funded period.
	_, err = sqlc.New(tx).ChangeFundedPrice(ctx, sqlc.ChangeFundedPriceParams{
		OrganizationID: org,
		SubscriptionID: d.ID,
		PriceID:        d.Items[0].Price.ID,
		PreviousPrice:  previous.PaddlePriceID,
		PeriodEnd:      pgconv.TimeToTimestamptz(d.Current.End),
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
	period := Period{
		Start: sub.PeriodStart.Time,
		End:   sub.PeriodEnd.Time,
	}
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
		start, end := d.Paid.Start.Truncate(time.Microsecond), d.Paid.End.Truncate(time.Microsecond)
		if end.Before(period.End) {
			return nil
		}
		if !start.Equal(period.Start) || !end.Equal(period.End) {
			return ErrUnbound
		}
	} else if d.Origin == "subscription_recurring" || d.Updated.Before(period.Start) || !d.Updated.Before(period.End) {
		return ErrInvalid
	}
	if d.ExtraLines > sub.ExtraLines && !sub.LinesReducedAt.Valid {
		return ErrUnbound
	}
	if state != "active" || price != d.Items[0].Price.ID {
		return ErrUnbound
	}
	total, err := strconv.ParseInt(d.Details.Totals.Total, 10, 64)
	if err != nil || total <= 0 || d.Currency != "USD" {
		return ErrInvalid
	}
	return wallet.Grant(ctx, tx, wallet.MonthlyGrant{
		LineQuantity:   min(d.ExtraLines, sub.ExtraLines),
		CustomerID:     d.Customer,
		TotalCents:     total,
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
	db      *pgxpool.Pool
	q       *sqlc.Queries
	client  *paddle.Client
	catalog *plans.Catalog
}

func NewService(db *pgxpool.Pool, client *paddle.Client, catalog *plans.Catalog) *Service {
	return &Service{
		db:      db,
		q:       sqlc.New(db),
		client:  client,
		catalog: catalog,
	}
}

// Paddle accepts commands. Only signed events change local access or money.
func (s *Service) Change(ctx context.Context, org uuid.UUID, r ChangeRequest) error {
	if r.Action == "concurrency" && (r.ExtraLines < 0 || r.ExtraLines > plans.MaxExtraLines) {
		return ErrInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		acquired, err := q.TryBillingSubscriptionChange(
			ctx,
			sqlc.TryBillingSubscriptionChangeParams{OrganizationID: org},
		)
		if err != nil {
			return err
		}
		if !acquired {
			return ErrConflict
		}
		return s.change(ctx, tx, org, r)
	})
}

func (s *Service) change(ctx context.Context, tx pgx.Tx, org uuid.UUID, r ChangeRequest) error {
	sub, err := s.q.WithTx(tx).GetCurrentBillingSubscription(
		ctx,
		sqlc.GetCurrentBillingSubscriptionParams{OrganizationID: org},
	)
	if err != nil {
		return err
	}
	if sub.ScheduledAction != nil || sub.PlanCode == string(plans.Sovereign) {
		return ErrConflict
	}
	id := sub.PaddleSubscriptionID
	if r.Action == "concurrency" {
		return s.changeLines(ctx, tx, org, sub, r.ExtraLines)
	}
	if r.Action == "change_plan" {
		m, err := s.catalog.Mapping(r.Plan)
		if err != nil {
			return ErrInvalid
		}
		if sub.Status != "active" || sub.PaddlePriceID == m.PriceID {
			return ErrConflict
		}
		return s.client.ChangePrice(ctx, id, m.PriceID, r.Plan == plans.Shield)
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

func (s *Service) changeLines(
	ctx context.Context,
	tx pgx.Tx,
	org uuid.UUID,
	sub sqlc.BillingSubscription,
	target int,
) error {
	code := plans.Code(sub.PlanCode)
	mapping, err := s.catalog.Mapping(code)
	if err != nil {
		return ErrConflict
	}
	plan, err := plans.Lookup(code)
	if err != nil {
		return err
	}
	if target < 0 || target > plan.MaxExtraLines {
		return ErrInvalid
	}
	if sub.Status != "active" || (code != plans.Core && code != plans.Shield) ||
		sub.PaddlePriceID != mapping.PriceID || sub.PaddleProductID != mapping.ProductID ||
		!sub.PeriodEnd.Valid || !time.Now().Before(sub.PeriodEnd.Time) {
		return ErrConflict
	}
	if target == int(sub.ExtraLines) {
		return nil
	}
	if target > int(sub.ExtraLines) {
		current, err := entitlements.NewService(tx).Resolve(ctx, org, time.Now())
		if err != nil {
			return err
		}
		if current.Code != code || sub.FundedLines != sub.ExtraLines {
			return ErrConflict
		}
	}
	return s.client.ChangeLines(ctx, sub.PaddleSubscriptionID, paddle.LineChange{
		BasePrice: mapping.PriceID,
		Line:      s.catalog.LinePrice(),
		Current:   int(sub.ExtraLines),
		Target:    target,
	})
}

func (s *Service) Current(ctx context.Context, org uuid.UUID) (*Subscription, error) {
	row, err := s.q.GetCurrentBillingSubscription(
		ctx,
		sqlc.GetCurrentBillingSubscriptionParams{OrganizationID: org},
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &Subscription{
		Plan:              row.PlanCode,
		ExtraLines:        row.ExtraLines,
		FundedLines:       row.FundedLines,
		Status:            row.Status,
		PeriodStart:       pgconv.TimestamptzToTimePtr(row.PeriodStart),
		PeriodEnd:         pgconv.TimestamptzToTimePtr(row.PeriodEnd),
		ScheduledAction:   row.ScheduledAction,
		ScheduledAt:       pgconv.TimestamptzToTimePtr(row.ScheduledAt),
		FailedPeriodStart: pgconv.TimestamptzToTimePtr(row.FailedPeriodStart),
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
	shield, err := c.Mapping(plans.Shield)
	if err != nil {
		return err
	}
	core, err := c.Mapping(plans.Core)
	if err != nil {
		return err
	}
	if sub.Status != "active" || sub.PaddlePriceID != shield.PriceID || !sub.PeriodEnd.Valid {
		return ErrUnbound
	}
	var positive *Item
	for i := range d.Items {
		item := &d.Items[i]
		if item.Price.ID == core.PriceID && item.Price.Product == core.ProductID {
			continue
		}
		if item.Price.ID != shield.PriceID || item.Price.Product != shield.ProductID || item.Quantity != 1 ||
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
		PreviousPrice:  core.PriceID,
		PriceID:        shield.PriceID,
		PeriodEnd:      sub.PeriodEnd,
	})
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrUnbound
	}
	if err = wallet.RecordFunding(ctx, tx, wallet.MonthlyGrant{
		OrganizationID: org,
		TransactionID:  d.ID,
		SubscriptionID: d.Subscription,
		CustomerID:     d.Customer,
		IsUpgrade:      true,
		TotalCents:     total,
		AmountMicros:   amount,
		End:            sub.PeriodEnd.Time,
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
	shield, _ := plans.Lookup(plans.Shield)
	core, _ := plans.Lookup(plans.Core)
	rate.Mul(rate, big.NewRat(shield.MonthlyCreditMicros-core.MonthlyCreditMicros, 1))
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
	now := time.Now().UTC()
	return emails.QueueOrganizationTx(ctx, tx, org, email.Request{
		Subject:  "Your subscription payment failed",
		Template: email.TemplatePaymentFailed,
		Data: email.Data{
			DetectedAt: &now,
			ConsoleURL: emails.ConsoleURL(),
		},
	})
}

// An add-on payment purchases capacity only. The subscription event supplies
// the target quantity and the transaction supplies the paid increase.
func fundLineChange(ctx context.Context, tx pgx.Tx, c *plans.Catalog, d Data) error {
	if d.Status != "completed" || d.ID == "" || d.Subscription == "" || d.Customer == "" ||
		d.Currency != "USD" {
		return ErrInvalid
	}
	total, err := strconv.ParseInt(d.Details.Totals.Total, 10, 64)
	if err != nil || total <= 0 {
		return ErrInvalid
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
	if !sub.PeriodEnd.Valid || !sub.PeriodStart.Valid {
		return ErrUnbound
	}
	var delta int
	for _, item := range d.Items {
		if !isLine(c, item) || !validLine(item) || item.Proration == nil {
			return ErrInvalid
		}
		pr := item.Proration
		start, end := pr.Period.Start, pr.Period.End.Truncate(time.Microsecond)
		if !start.Before(end) || start.IsZero() {
			return ErrInvalid
		}
		if end.Before(sub.PeriodEnd.Time) || !end.After(time.Now()) ||
			sub.LinesReducedAt.Valid && !start.After(sub.LinesReducedAt.Time) {
			return nil
		}
		if !end.Equal(sub.PeriodEnd.Time) || start.Before(sub.PeriodStart.Time) {
			return ErrUnbound
		}
		if !decimalRate.MatchString(strings.TrimPrefix(pr.Rate, "-")) {
			return ErrInvalid
		}
		rate, ok := new(big.Rat).SetString(pr.Rate)
		if !ok || rate.Sign() == 0 || new(big.Rat).Abs(rate).Cmp(big.NewRat(1, 1)) > 0 {
			return ErrInvalid
		}
		delta += rate.Sign() * item.Quantity
	}
	if delta <= 0 || delta > plans.MaxExtraLines {
		return ErrInvalid
	}
	target := sub.FundedLines + int32(delta)
	plan, err := plans.Lookup(plans.Code(sub.PlanCode))
	if err != nil {
		return ErrUnbound
	}
	if sub.Status != "active" || (plan.Code != plans.Core && plan.Code != plans.Shield) ||
		target > sub.ExtraLines || int(target) > plan.MaxExtraLines {
		// Retry a payment that arrived before its subscription snapshot.
		return ErrUnbound
	}
	if err = q.RecordBillingFunding(ctx, sqlc.RecordBillingFundingParams{
		TransactionID:  d.ID,
		OrganizationID: org,
		CustomerID:     d.Customer,
		SubscriptionID: &d.Subscription,
		PeriodEnd:      sub.PeriodEnd,
		TotalCents:     total,
		LineQuantity:   int32(delta),
	}); err != nil {
		return err
	}
	return wallet.FundLines(ctx, tx, org, d.Subscription, sub.PeriodEnd.Time, target)
}
