package credentials

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/platform/email"
)

func (s Service) publishPasswordChange(ctx context.Context, tx pgx.Tx, to string, create bool) error {
	if s.Emails == nil {
		return nil
	}
	subject, template := "Your Kegryn password changed", email.TemplatePasswordChanged
	if create {
		subject, template = "A password was added to your account", email.TemplatePasswordCreated
	}
	now := time.Now().UTC()
	_, err := s.Emails.QueueTx(ctx, tx, email.Request{
		To:       to,
		Subject:  subject,
		Template: template,
		Data: email.Data{
			DetectedAt: &now,
			ConsoleURL: s.Emails.ConsoleURL(),
		},
	})
	return err
}
