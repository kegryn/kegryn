package users

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/identity/challenges"
	"github.com/kegryn/kegryn/server/internal/identity/sessions"
	"github.com/kegryn/kegryn/server/internal/integrations/reloop"
	"github.com/kegryn/kegryn/server/internal/platform/email"
	"github.com/ulule/limiter/v3"
)

type Service struct {
	Repository sessions.Repository
	Keys       challenges.Keys
	Mail       *reloop.Client
	Emails     *email.Service
	Store      limiter.Store
}

func Register(ctx context.Context, q *sqlc.Queries, f sqlc.AuthFlow, value string) (sqlc.User, error) {
	if f.State != "registration" || !f.VerifiedAt.Valid || f.Identifier == nil || f.UserID != nil {
		return sqlc.User{}, ErrVerificationRequired
	}
	n, err := name(value)
	if err != nil {
		return sqlc.User{}, err
	}
	return (Repository{Q: q}).createVerified(ctx, *f.Identifier, n)
}

func rename(ctx context.Context, q *sqlc.Queries, id uuid.UUID, value string) (sqlc.User, error) {
	n, err := name(value)
	if err != nil {
		return sqlc.User{}, err
	}
	return q.UpdateIdentityUserName(ctx, sqlc.UpdateIdentityUserNameParams{
		ID:   id,
		Name: n,
	})
}

func (s Service) Profile(
	ctx context.Context,
	current sessions.Current,
	input ProfileInput,
) (sqlc.User, error) {
	var profile sqlc.User
	err := s.Repository.WithCurrent(ctx, current, func(tx pgx.Tx, account sessions.Account) error {
		q := sqlc.New(tx)
		profile = account.User
		if input.Name == nil {
			return nil
		}
		var err error
		profile, err = rename(ctx, q, account.User.ID, *input.Name)
		if err != nil {
			return err
		}
		return q.AuditIdentity(ctx, sqlc.AuditIdentityParams{
			UserID: account.User.ID,
			Action: "identity.profile",
		})
	})
	return profile, err
}

func (s Service) Delete(ctx context.Context, current sessions.Current) error {
	return s.Repository.WithCurrent(ctx, current, func(tx pgx.Tx, a sessions.Account) error {
		if !sessions.Recent(a.Session) {
			return ErrRecentProof
		}
		q := sqlc.New(tx)
		id := a.User.ID
		owns, err := q.OwnsOrganization(ctx, sqlc.OwnsOrganizationParams{UserID: id})
		if err != nil {
			return err
		}
		if owns {
			return ErrOwner
		}
		if err := q.DeletePasswordCredential(
			ctx,
			sqlc.DeletePasswordCredentialParams{UserID: id},
		); err != nil {
			return err
		}
		if err := q.DeleteUserMemberships(ctx, sqlc.DeleteUserMembershipsParams{UserID: id}); err != nil {
			return err
		}
		if err := q.RetireUser(ctx, sqlc.RetireUserParams{ID: id}); err != nil {
			return err
		}
		if err := invalidateAccount(ctx, q, id, "identity.account.deleted", false); err != nil {
			return err
		}
		return s.notify(ctx, tx, a.User, email.TemplateAccountDeletion, "Your Kegryn account was deleted")
	})
}

func (s Service) Disable(ctx context.Context, id uuid.UUID) error {
	return s.setDisabled(ctx, id, true)
}

func (s Service) Enable(ctx context.Context, id uuid.UUID) error {
	return s.setDisabled(ctx, id, false)
}

func (s Service) setDisabled(ctx context.Context, id uuid.UUID, disabled bool) error {
	return pgx.BeginFunc(ctx, s.Repository.DB, func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		user, err := q.SetUserDisabled(ctx, sqlc.SetUserDisabledParams{
			ID:       id,
			Disabled: disabled,
		})
		if err != nil {
			return err
		}
		if !disabled {
			return invalidateAccount(ctx, q, id, "identity.account.enabled", true)
		}
		if err := invalidateAccount(ctx, q, id, "identity.account.disabled", true); err != nil {
			return err
		}
		return s.notify(ctx, tx, user, email.TemplateAccountDisabled, "Your Kegryn account was disabled")
	})
}

func invalidateAccount(ctx context.Context, q *sqlc.Queries, id uuid.UUID, action string, system bool) error {
	if err := sessions.RevokeAll(ctx, q, id); err != nil {
		return err
	}
	if err := q.CancelEmailChanges(ctx, sqlc.CancelEmailChangesParams{UserID: &id}); err != nil {
		return err
	}
	event := sqlc.AuditAccountChangeParams{
		ActorType: "user",
		ActorID:   &id,
		TargetID:  id,
		Action:    action,
	}
	if system {
		event.ActorType = "system"
		event.ActorID = nil
	}
	return q.AuditAccountChange(ctx, event)
}

func (s Service) notify(ctx context.Context, tx pgx.Tx, user sqlc.User, template, subject string) error {
	now := time.Now().UTC()
	data := email.Data{
		DetectedAt: &now,
		ConsoleURL: s.Emails.ConsoleURL(),
	}
	if template == email.TemplateAccountDeletion {
		data.Name = "there"
		if user.Name != nil && *user.Name != "" {
			data.Name = *user.Name
		}
		data.DeletedAt = &now
	}
	_, err := s.Emails.QueueTx(ctx, tx, email.Request{
		To:       user.Email,
		Template: template,
		Subject:  subject,
		Data:     data,
	})
	return err
}

func (s Service) ChangeEmail(
	ctx context.Context,
	current sessions.Current,
	address string,
	resend bool,
) error {
	var flow sqlc.AuthFlow
	var code string
	if !resend {
		normalized, err := Normalize(address)
		if err != nil {
			return err
		}
		address = normalized
	}
	err := s.Repository.WithCurrent(ctx, current, func(tx pgx.Tx, a sessions.Account) error {
		if !sessions.Recent(a.Session) {
			return ErrRecentProof
		}
		q := sqlc.New(tx)
		var err error
		if resend {
			flow, err = lockChange(ctx, q, current)
			if err != nil {
				return err
			}
			address = *flow.Identifier
		} else if address == a.User.Email {
			return ErrInvalidEmail
		}
		if err := s.limitChange(ctx, current.UserID, address); err != nil {
			return err
		}
		if resend {
			if _, err = q.RevokeAuthFlowChallenges(
				ctx,
				sqlc.RevokeAuthFlowChallengesParams{FlowID: flow.ID},
			); err != nil {
				return err
			}
			flow, err = q.AdvanceEmailChange(ctx, sqlc.AdvanceEmailChangeParams{ID: flow.ID})
		} else {
			if err = q.CancelEmailChanges(
				ctx,
				sqlc.CancelEmailChangesParams{UserID: &current.UserID},
			); err != nil {
				return err
			}
			flow, err = q.CreateEmailChange(ctx, sqlc.CreateEmailChangeParams{
				TokenHash: sessions.Digest(
					sessions.Token(),
				),
				UserID:          &current.UserID,
				ChangeSessionID: &current.SessionID,
				Identifier:      &address,
			})
		}
		if err != nil {
			return err
		}
		code, err = s.Keys.Create(ctx, q, flow, challenges.PurposeEmailChange)
		return err
	})
	if err != nil {
		return err
	}
	err = challenges.Deliver(ctx, sqlc.New(s.Repository.DB), s.Mail, challenges.Delivery{
		TokenHash: flow.TokenHash,
		Version:   flow.Version,
		ExpiresAt: flow.ExpiresAt.Time,
		Recipient: address,
		Purpose:   challenges.PurposeEmailChange,
	}, code)
	if errors.Is(err, challenges.ErrSuperseded) {
		return ErrChange
	}
	return err
}

func (s Service) limitChange(ctx context.Context, id uuid.UUID, address string) error {
	for _, rule := range []struct {
		key    string
		period time.Duration
		limit  int64
	}{
		{"change:" + id.String(), 10 * time.Minute, 5},
		{"cooldown:" + id.String(), 45 * time.Second, 1},
		{"send:" + sessions.Digest(address), 10 * time.Minute, 5},
	} {
		budget, err := limiter.New(s.Store, limiter.Rate{
			Period: rule.period,
			Limit:  rule.limit,
		}).
			Get(ctx, "identity:"+rule.key)
		if err != nil {
			return err
		}
		if budget.Reached {
			return ErrLimited
		}
	}
	return nil
}

func (s Service) VerifyEmail(ctx context.Context, current sessions.Current, code string) error {
	rejected := false
	err := s.Repository.WithCurrent(ctx, current, func(tx pgx.Tx, a sessions.Account) error {
		if !sessions.Recent(a.Session) {
			return ErrRecentProof
		}
		q := sqlc.New(tx)
		flow, err := lockChange(ctx, q, current)
		if err != nil {
			return err
		}
		purpose, valid, err := s.Keys.Verify(ctx, q, flow, code)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrCode
		}
		if err != nil {
			return err
		}
		if !valid || purpose != challenges.PurposeEmailChange {
			// Commit the failed attempt before reporting invalid proof.
			rejected = true
			return nil
		}
		err = q.ReplaceUserEmail(ctx, sqlc.ReplaceUserEmailParams{
			ID:    current.UserID,
			Email: *flow.Identifier,
		})
		var conflict *pgconn.PgError
		if errors.As(err, &conflict) && conflict.Code == "23505" {
			return ErrAlreadyRegistered
		}
		if err != nil {
			return err
		}
		if err = invalidateAccount(ctx, q, current.UserID, "identity.email.changed", false); err != nil {
			return err
		}
		for _, address := range []string{a.User.Email, *flow.Identifier} {
			user := a.User
			user.Email = address
			if err = s.notify(
				ctx,
				tx,
				user,
				email.TemplateEmailChanged,
				"Your Kegryn email address changed",
			); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil && rejected {
		return ErrCode
	}
	return err
}
