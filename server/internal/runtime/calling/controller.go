package calling

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

var ErrCallControlUnavailable = errors.New("SIP call control is not configured")

type Controller struct{}

func NewController() *Controller {
	return &Controller{}
}

func (*Controller) Answer(context.Context, string) error {
	return ErrCallControlUnavailable
}

func (*Controller) Hangup(context.Context, string) error {
	return ErrCallControlUnavailable
}

func (*Controller) SetMaxDuration(context.Context, string, int32) error {
	return ErrCallControlUnavailable
}

func (*Controller) Transfer(context.Context, string, TransferRequest) error {
	return ErrCallControlUnavailable
}

func (*Controller) Hold(context.Context, string) error {
	return ErrCallControlUnavailable
}

func (*Controller) Resume(context.Context, string) error {
	return ErrCallControlUnavailable
}

func (*Controller) PlayAudio(context.Context, string, string) error {
	return ErrCallControlUnavailable
}

func (*Controller) StopPlayback(context.Context, string) error {
	return ErrCallControlUnavailable
}

func (*Controller) Record(context.Context, string, RecordRequest) error {
	return ErrCallControlUnavailable
}

func (*Controller) SendDTMF(context.Context, string, string) error {
	return ErrCallControlUnavailable
}

func (*Controller) SetCallID(context.Context, string, uuid.UUID) error {
	return ErrCallControlUnavailable
}

func (*Controller) ChannelExists(context.Context, string) (bool, error) {
	return false, ErrCallControlUnavailable
}
