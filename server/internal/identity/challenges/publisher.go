package challenges

import (
	"context"

	"github.com/kegryn/kegryn/server/internal/platform/email"
)

type Mailer interface {
	Send(context.Context, string, string, string, string) (string, error)
}

type Publisher struct {
	Mail Mailer
}

// Deliver synchronously after commit. The plaintext code never enters an outbox.
func (p Publisher) Deliver(ctx context.Context, recipient string, purpose Purpose, code string) error {
	var name string
	switch purpose {
	case PurposeEmailLogin:
		name = email.TemplateLoginCode
	case PurposeEmailVerification:
		name = email.TemplateVerifyEmail
	case PurposePasswordRecovery:
		name = email.TemplateRecoveryCode
	default:
		return ErrInvalidChallenge
	}
	body, err := email.NewRenderer().VerificationCode(name, code)
	if err != nil {
		return err
	}
	_, err = p.Mail.Send(ctx, recipient, body.Subject, body.HTML, body.Text)
	return err
}
