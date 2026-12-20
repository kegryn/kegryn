package paddle

import (
	"context"
	"strconv"

	sdk "github.com/PaddleHQ/paddle-go-sdk/v6"
)

// A non-catalog price carries the server-generated attempt ID. The charge
// response is a subscription, so only the completed transaction funds a wallet.
func (c *Client) Recharge(ctx context.Context, subscription, product, attempt string, cents int64) error {
	item := sdk.NewCreateSubscriptionChargeItemsSubscriptionChargeItemCreateWithPrice(
		&sdk.SubscriptionChargeItemCreateWithPrice{
			Quantity: 1,
			Price: sdk.SubscriptionChargeCreateWithPrice{
				ProductID:   product,
				Description: "Kegryn prepaid recharge",
				TaxMode:     sdk.TaxModeExternal,
				UnitPrice: sdk.Money{
					Amount:       strconv.FormatInt(cents, 10),
					CurrencyCode: sdk.CurrencyCodeUSD,
				},
				CustomData: sdk.CustomData{"kegryn_recharge_id": attempt},
			},
		},
	)
	failure := sdk.SubscriptionOnPaymentFailurePreventChange
	_, err := c.CreateSubscriptionCharge(ctx, &sdk.CreateSubscriptionChargeRequest{
		SubscriptionID:   subscription,
		EffectiveFrom:    sdk.EffectiveFromImmediately,
		OnPaymentFailure: &failure,
		Items:            []sdk.CreateSubscriptionChargeItems{*item},
	})
	return err
}
