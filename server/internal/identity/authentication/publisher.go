package authentication

import (
	"context"

	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/platform/email"
)

func (s Service) publishCompletion(ctx context.Context, q *sqlc.Queries, to string, cmd Command) error {
	switch cmd.Action {
	case "register":
		return s.Emails.QueueTo(ctx, q, to, email.TemplateWelcome, email.Data{})
	case "reset":
		return s.Emails.QueueTo(ctx, q, to, email.TemplatePasswordReset, email.Data{})
	default:
		device := cmd.device
		if device == "" {
			device = "Unknown device"
		}
		return s.Emails.QueueTo(ctx, q, to, email.TemplateNewSignIn, email.Data{Device: device})
	}
}
