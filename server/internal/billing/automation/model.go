package automation

import "errors"

var ErrSettings = errors.New("invalid wallet settings")
var ErrSubscription = errors.New("automatic recharge requires an active Paddle subscription")
