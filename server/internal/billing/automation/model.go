package automation

import (
	"context"
	"errors"
)

var ErrSettings = errors.New("invalid wallet settings")
var ErrSubscription = errors.New("automatic recharge requires an active Paddle subscription")

type recharger interface {
	Recharge(ctx context.Context, subscription, product, attempt string, cents int64) error
}
