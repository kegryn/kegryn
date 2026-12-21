package paddle

import (
	"context"
	"errors"
	"net/url"

	sdk "github.com/PaddleHQ/paddle-go-sdk/v6"
)

var ErrCheckoutUnavailable = errors.New("Paddle transaction has no usable checkout")

type Checkout struct {
	TransactionID string
	URL           string
}

func (c *Client) CreateCheckout(ctx context.Context, customer *string, price string) (Checkout, error) {
	return c.CreateTransactionCheckout(ctx, customer, price, 1)
}

func (c *Client) CreateTransactionCheckout(
	ctx context.Context,
	customer *string,
	price string,
	quantity int,
) (Checkout, error) {
	item := sdk.NewCreateTransactionItemsTransactionItemFromCatalog(&sdk.TransactionItemFromCatalog{
		PriceID:  price,
		Quantity: quantity,
	})
	transaction, err := c.CreateTransaction(ctx, &sdk.CreateTransactionRequest{
		CustomerID: customer,
		Items:      []sdk.CreateTransactionItems{*item},
	})
	if err != nil {
		return Checkout{}, err
	}
	return checkout(transaction)
}

func (c *Client) ResumeCheckout(ctx context.Context, id string) (Checkout, error) {
	transaction, err := c.GetTransaction(ctx, &sdk.GetTransactionRequest{TransactionID: id})
	if err != nil {
		return Checkout{}, err
	}
	if transaction == nil || transaction.ID != id ||
		(transaction.Status != "draft" && transaction.Status != "ready") {
		return Checkout{}, ErrCheckoutUnavailable
	}
	return checkout(transaction)
}

func checkout(transaction *sdk.Transaction) (Checkout, error) {
	if transaction == nil || transaction.ID == "" || transaction.Checkout == nil ||
		transaction.Checkout.URL == nil {
		return Checkout{}, ErrCheckoutUnavailable
	}
	raw := *transaction.Checkout.URL
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return Checkout{}, ErrCheckoutUnavailable
	}
	ids := u.Query()["_ptxn"]
	if len(ids) != 1 || ids[0] != transaction.ID {
		return Checkout{}, ErrCheckoutUnavailable
	}
	return Checkout{
		TransactionID: transaction.ID,
		URL:           raw,
	}, nil
}
