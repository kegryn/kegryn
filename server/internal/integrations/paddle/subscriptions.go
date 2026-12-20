package paddle

import (
	"context"
	"net/url"

	sdk "github.com/PaddleHQ/paddle-go-sdk/v6"
)

func (c *Client) ChangePrice(ctx context.Context, id, price string, upgrade bool) error {
	req := &sdk.UpdateSubscriptionRequest{
		SubscriptionID: id,
		Items: sdk.NewPatchField([]sdk.UpdateSubscriptionItems{{
			SubscriptionUpdateItemFromCatalog: &sdk.SubscriptionUpdateItemFromCatalog{
				PriceID:  price,
				Quantity: 1,
			},
		}}),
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
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return "", ErrCheckoutUnavailable
	}
	return link, nil
}
