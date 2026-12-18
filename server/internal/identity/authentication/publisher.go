package authentication

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/platform/email"
)

func (s Service) publishCompletion(ctx context.Context, tx pgx.Tx, to string, cmd Command) error {
	if s.Emails == nil {
		return nil
	}
	now := time.Now().UTC()
	req := email.Request{
		To: to,
		Data: email.Data{
			DetectedAt: &now,
			ConsoleURL: s.Emails.ConsoleURL(),
		},
	}
	switch cmd.Action {
	case "reset":
		req.Subject = "Your Kegryn password was reset"
		req.Template = email.TemplatePasswordReset
	case "verify", "authenticate":
		req.Subject = "New sign-in to Kegryn"
		req.Template = email.TemplateNewSignIn
		req.Data.Device = cmd.device
		if req.Data.Device == "" {
			req.Data.Device = "Unknown device"
		}
	default:
		return nil
	}
	_, err := s.Emails.QueueTx(ctx, tx, req)
	return err
}
