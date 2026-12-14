package subscriptions

import (
	"context"
	"errors"
	"math/big"
	"regexp"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/billing/wallet"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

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
		if item.Price.ID != growth.PriceID || item.Price.Product != growth.ProductID || item.Quantity != 1 || positive != nil {
			return ErrInvalid
		}
		positive = item
	}
	if positive == nil || positive.Proration == nil {
		return ErrInvalid
	}
	pr := positive.Proration
	if !pr.Period.End.Equal(sub.PeriodEnd.Time) || pr.Period.Start.Before(sub.PeriodStart.Time) || !pr.Period.Start.Before(pr.Period.End) {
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
	n, err := q.ChangeFundedPrice(ctx, sqlc.ChangeFundedPriceParams{OrganizationID: org,
		SubscriptionID: d.Subscription, PreviousPrice: starter.PriceID, PriceID: growth.PriceID, PeriodEnd: sub.PeriodEnd,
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
