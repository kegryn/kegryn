package challenges

import (
	"context"

	"github.com/kegryn/kegryn/server/internal/platform/email"
)

type Mailer interface {
	Send(context.Context, string, string, string) (string, error)
}

type Publisher struct {
	Mail Mailer
}

// Deliver synchronously after commit. The plaintext code never enters an outbox.
func (p Publisher) Deliver(ctx context.Context, recipient, code string) error {
	html, err := email.NewRenderer().VerificationCode(code)
	if err != nil {
		return err
	}
	_, err = p.Mail.Send(ctx, recipient, "Your Kegryn verification code", html)
	return err
}
