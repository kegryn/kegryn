package paddle

import (
	"context"
	"errors"
	"net/url"
	"strings"

	sdk "github.com/PaddleHQ/paddle-go-sdk/v6"
)

func catalogItem(price string, quantity int) sdk.UpdateSubscriptionItems {
	return sdk.UpdateSubscriptionItems{
		SubscriptionUpdateItemFromCatalog: &sdk.SubscriptionUpdateItemFromCatalog{
			PriceID:  price,
			Quantity: quantity,
		},
	}
}

func (c *Client) ChangePrice(ctx context.Context, id, price string, upgrade bool) error {
	// Replacing the full item list also removes Growth lines on downgrade.
	return c.replaceItems(ctx, id, []sdk.UpdateSubscriptionItems{catalogItem(price, 1)}, upgrade)
}

type LineChange struct {
	BasePrice string
	Line      PriceSpec
	Current   int
	Target    int
}

func (c *Client) ChangeLines(ctx context.Context, id string, change LineChange) error {
	base, line, current, target := change.BasePrice, change.Line.PriceID, change.Current, change.Target
	if target < 0 || target > change.Line.Maximum {
		return ErrSubscriptionChanged
	}
	if target > current {
		if err := c.ValidatePrice(ctx, change.Line); err != nil {
			return err
		}
	}

	// A stale local reduction must never become a free increase on Paddle.
	live, err := c.GetSubscription(ctx, &sdk.GetSubscriptionRequest{SubscriptionID: id})
	if err != nil {
		return err
	}
	if live == nil || live.ID != id || live.Status != "active" || live.ScheduledChange != nil {
		return ErrSubscriptionChanged
	}
	foundBase, foundLines := false, false
	for _, item := range live.Items {
		switch {
		case item.Price.ID == base && item.Quantity == 1 && !foundBase:
			foundBase = true
		case item.Price.ID == line && item.Quantity == current && current > 0 && !foundLines:
			foundLines = true
		default:
			return ErrSubscriptionChanged
		}
	}
	if !foundBase || foundLines != (current > 0) {
		return ErrSubscriptionChanged
	}
	items := []sdk.UpdateSubscriptionItems{catalogItem(base, 1)}
	if target > 0 {
		items = append(items, catalogItem(line, target))
	}
	return c.replaceItems(ctx, id, items, target > current)
}

var ErrSubscriptionChanged = errors.New("Paddle subscription changed")

func (c *Client) replaceItems(
	ctx context.Context,
	id string,
	items []sdk.UpdateSubscriptionItems,
	upgrade bool,
) error {
	req := &sdk.UpdateSubscriptionRequest{
		SubscriptionID:       id,
		Items:                sdk.NewPatchField(items),
		ProrationBillingMode: sdk.NewPatchField(sdk.ProrationBillingModeDoNotBill),
	}
	if upgrade {
		req.ProrationBillingMode = sdk.NewPatchField(sdk.ProrationBillingModeProratedImmediately)
		req.OnPaymentFailure = sdk.NewPatchField(sdk.SubscriptionOnPaymentFailurePreventChange)
	}
	_, err := c.UpdateSubscription(ctx, req)
	return err
}

func (c *Client) Schedule(ctx context.Context, id, action string) error {
	next := sdk.EffectiveFromNextBillingPeriod
	switch action {
	case "cancel":
		_, err := c.CancelSubscription(ctx, &sdk.CancelSubscriptionRequest{
			SubscriptionID: id,
			EffectiveFrom:  &next,
		})
		return err
	case "pause":
		_, err := c.PauseSubscription(ctx, &sdk.PauseSubscriptionRequest{
			SubscriptionID: id,
			EffectiveFrom:  &next,
		})
		return err
	case "resume":
		now := sdk.EffectiveFromImmediately
		_, err := c.ResumeSubscription(ctx, &sdk.ResumeSubscriptionRequest{
			SubscriptionID: id,
			ResumeImmediately: &sdk.ResumeImmediately{
				EffectiveFrom: &now,
				OnResume:      sdk.SubscriptionOnResumeStartNewBillingPeriod,
			},
		})
		return err
	}
	return ErrCheckoutUnavailable
}

func (c *Client) Portal(ctx context.Context, customer string) (string, error) {
	session, err := c.CreateCustomerPortalSession(
		ctx,
		&sdk.CreateCustomerPortalSessionRequest{CustomerID: customer},
	)
	if err != nil {
		return "", err
	}
	if session == nil || session.CustomerID != customer {
		return "", ErrCheckoutUnavailable
	}
	link := session.URLs.General.Overview
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || !strings.HasSuffix(u.Hostname(), ".paddle.com") ||
		u.User != nil ||
		u.Port() != "" {
		return "", ErrCheckoutUnavailable
	}
	return link, nil
}
