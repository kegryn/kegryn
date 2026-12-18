package challenges

import (
	"context"

	"github.com/kegryn/kegryn/server/internal/integrations/reloop"
	"github.com/kegryn/kegryn/server/internal/platform/email"
)

type Publisher struct {
	Mail *reloop.Client
}

// Deliver synchronously after commit. The plaintext code never enters an outbox.
func (p Publisher) Deliver(ctx context.Context, recipient string, purpose Purpose, code string) error {
	var name, subject string
	switch purpose {
	case PurposeEmailLogin:
		name, subject = email.TemplateLoginCode, "Your Kegryn sign-in code"
	case PurposeEmailVerification:
		name, subject = email.TemplateVerifyEmail, "Verify your email address"
	case PurposePasswordRecovery:
		name, subject = email.TemplateRecoveryCode, "Your Kegryn password reset code"
	default:
		return ErrInvalidChallenge
	}
	html, err := email.NewRenderer().VerificationCode(name, code)
	if err != nil {
		return err
	}
	_, err = p.Mail.Send(ctx, recipient, subject, html)
	return err
}
