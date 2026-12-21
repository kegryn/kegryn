package authentication

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/identity/challenges"
	"github.com/kegryn/kegryn/server/internal/identity/credentials"
	"github.com/kegryn/kegryn/server/internal/identity/recovery"
	"github.com/kegryn/kegryn/server/internal/identity/sessions"
	"github.com/kegryn/kegryn/server/internal/identity/users"
	"github.com/kegryn/kegryn/server/internal/integrations/reloop"
	"github.com/kegryn/kegryn/server/internal/platform/email"
	"github.com/ulule/limiter/v3"
)

type Service struct {
	DB     *pgxpool.Pool
	Keys   challenges.Keys
	Mail   *reloop.Client
	Emails *email.Service
	Store  limiter.Store
}

func (s Service) Execute(ctx context.Context, token string, cmd Command) (AuthFlow, error) {
	var out AuthFlow
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		var err error
		switch cmd.Action {
		case "start":
			out, err = startFlow(ctx, q, token)
			if err == nil && cmd.Email != "" {
				out, err = s.advance(ctx, q, token, Command{
					Action:  "identify",
					Version: out.Version,
					Email:   cmd.Email,
				})
			}
		default:
			out, err = s.advance(ctx, q, token, cmd)
			if err == nil && out.Session != "" && out.Email != nil {
				return s.queueCompletionEmail(ctx, tx, *out.Email, cmd)
			}
		}
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return AuthFlow{}, s.flowFailure(ctx, token, ErrConflict)
	}
	if err != nil {
		return AuthFlow{}, err
	}
	if out.delivery != "" {
		err = challenges.Deliver(ctx, sqlc.New(s.DB), s.Mail, challenges.Delivery{
			TokenHash: sessions.Digest(token),
			Version:   out.Version,
			ExpiresAt: out.ExpiresAt,
			Recipient: *out.Email,
			Purpose:   out.purpose,
		}, out.delivery)
		out.delivery = ""
		if errors.Is(err, challenges.ErrSuperseded) {
			return AuthFlow{}, s.flowFailure(ctx, token, ErrConflict)
		}
		if errors.Is(err, challenges.ErrDelivery) {
			return out, ErrDelivery
		}
		if err != nil {
			return AuthFlow{}, err
		}
	}
	return out, nil
}

func view(flow sqlc.AuthFlow, err error) (AuthFlow, error) {
	return AuthFlow{
		State:     flow.State,
		Version:   flow.Version,
		Email:     flow.Identifier,
		Method:    flow.Method,
		ExpiresAt: flow.ExpiresAt.Time,
	}, err
}

// Lock order: flow, user, challenge or credential, sessions.
// All operations here use the same transaction. An invalid OTP returns a
// rejected result with no error so its attempt survives commit.
func (s Service) advance(ctx context.Context, q *sqlc.Queries, token string, cmd Command) (AuthFlow, error) {
	var out AuthFlow
	key := sessions.Digest(token)
	flow, err := q.LockActiveAuthFlow(ctx, sqlc.LockActiveAuthFlowParams{TokenHash: key})
	if err != nil {
		return out, err
	}
	if flow.Version != cmd.Version {
		return out, ErrConflict
	}
	if err := s.checkBudget(ctx, flow, cmd); err != nil {
		return out, err
	}

	var previousPurpose challenges.Purpose
	// Resend inherits the purpose of the previous challenge under the flow lock.
	if cmd.Action == "resend" {
		if flow.State != StateEmailVerification {
			return out, ErrConflict
		}
		purpose, err := q.GetResendPurpose(ctx, sqlc.GetResendPurposeParams{
			FlowID:      flow.ID,
			FlowVersion: flow.Version,
		})
		if err != nil {
			return out, err
		}
		previousPurpose = challenges.Purpose(purpose)
	}

	switch cmd.Action {
	case "identify", "cancel", "password", "otp", "recover", "resend":
		_, err = q.RevokeAuthFlowChallenges(ctx, sqlc.RevokeAuthFlowChallengesParams{FlowID: flow.ID})
		if err != nil {
			return out, err
		}
	}

	switch cmd.Action {
	case "identify":
		email, err := users.Normalize(cmd.Email)
		if err != nil {
			return out, err
		}
		return view(q.IdentifyAuthFlow(ctx, sqlc.IdentifyAuthFlowParams{
			Identifier:      &email,
			TokenHash:       key,
			ExpectedVersion: flow.Version,
		}))
	case "cancel":
		return view(q.CancelAuthFlow(ctx, sqlc.CancelAuthFlowParams{
			TokenHash:       key,
			ExpectedVersion: flow.Version,
		}))
	case "password", "otp", "recover", "resend":
		return s.selectMethod(ctx, q, flow, cmd.Action, previousPurpose)
	}

	if flow.Identifier == nil {
		return out, ErrConflict
	}
	user, err := resolveUser(ctx, q, flow, cmd)
	if err != nil {
		return out, err
	}

	var next string
	var id *uuid.UUID
	if user.ID != uuid.Nil {
		id = &user.ID
	}
	switch cmd.Action {
	case "register":
		return complete(ctx, q, flow, user.ID, cmd)
	case "reset":
		if err = recovery.Reset(ctx, q, flow, cmd.Password); err != nil {
			return out, err
		}
	case "authenticate":
		if flow.State != StatePassword {
			return out, ErrConflict
		}
		err = credentials.Authenticate(ctx, q, user.ID, cmd.Password)
		if err != nil {
			return out, err
		}
		if !user.EmailVerifiedAt.Valid {
			return out, ErrDenied
		}
		next = StatePassword
	case "verify":
		if flow.State != StateEmailVerification {
			return out, ErrConflict
		}
		purpose, valid, err := s.Keys.Verify(ctx, q, flow, cmd.Code)
		if errors.Is(err, pgx.ErrNoRows) {
			return out, ErrDenied
		}
		if err != nil {
			return out, err
		}
		if !valid {
			return AuthFlow{State: "rejected"}, nil
		}
		switch purpose {
		case challenges.PurposeEmailVerification:
			if id != nil {
				return out, ErrConflict
			}
			next = StateRegistration
		case challenges.PurposeEmailLogin, challenges.PurposePasswordRecovery:
			if id == nil {
				return AuthFlow{State: "rejected"}, nil
			}
			if _, err = q.MarkIdentityUserEmailVerified(
				ctx,
				sqlc.MarkIdentityUserEmailVerifiedParams{
					ID:    *id,
					Email: *flow.Identifier,
				},
			); err != nil {
				return out, err
			}
			next = StateEmailVerification
			if purpose == challenges.PurposePasswordRecovery {
				next = StateRecovery
			}
		default:
			return out, ErrConflict
		}
	default:
		return out, ErrConflict
	}
	if next != "" {
		flow, err = q.MarkAuthFlowVerified(
			ctx,
			sqlc.MarkAuthFlowVerifiedParams{
				ID:              flow.ID,
				ExpectedVersion: flow.Version,
				ExpectedState:   flow.State,
				UserID:          id,
				NextState:       next,
			},
		)
		if err != nil || next == StateRegistration || next == StateRecovery {
			return view(flow, err)
		}
	}
	if id == nil {
		return AuthFlow{}, ErrDenied
	}
	return complete(ctx, q, flow, *id, cmd)
}

func complete(
	ctx context.Context,
	q *sqlc.Queries,
	flow sqlc.AuthFlow,
	id uuid.UUID,
	cmd Command,
) (AuthFlow, error) {
	if id == uuid.Nil || flow.Method == nil {
		return AuthFlow{}, ErrDenied
	}
	flow, err := q.CompleteVerifiedAuthFlow(ctx, sqlc.CompleteVerifiedAuthFlowParams{
		ID:              flow.ID,
		ExpectedVersion: flow.Version,
		UserID:          &id,
	})
	if err != nil {
		return AuthFlow{}, err
	}
	if err = q.AuditIdentity(
		ctx,
		sqlc.AuditIdentityParams{
			UserID: id,
			Action: "identity." + cmd.Action,
		},
	); err != nil {
		return AuthFlow{}, err
	}
	out, _ := view(flow, nil)
	out.Session, err = sessions.Issue(ctx, q, id, *flow.Method)
	return out, err
}

func (s Service) selectMethod(
	ctx context.Context,
	q *sqlc.Queries,
	flow sqlc.AuthFlow,
	action string,
	purpose challenges.Purpose,
) (AuthFlow, error) {
	method := "email_otp"
	if action == "password" {
		method = "password"
	}
	flow, err := q.SelectAuthFlowMethod(
		ctx,
		sqlc.SelectAuthFlowMethodParams{
			TokenHash:       flow.TokenHash,
			ExpectedVersion: flow.Version,
			Method:          &method,
		},
	)
	if err != nil || method == "password" {
		return view(flow, err)
	}
	recent, err := q.RecentlySent(ctx, sqlc.RecentlySentParams{FlowID: flow.ID})
	if err != nil {
		return AuthFlow{}, err
	}
	if recent {
		return AuthFlow{}, ErrLimited
	}
	switch action {
	case "otp":
		_, err = (users.Repository{Q: q}).ByEmail(ctx, *flow.Identifier)
		if errors.Is(err, pgx.ErrNoRows) {
			purpose = challenges.PurposeEmailVerification
		} else if err != nil {
			return AuthFlow{}, err
		} else {
			purpose = challenges.PurposeEmailLogin
		}
	case "recover":
		purpose = challenges.PurposePasswordRecovery
	}
	out, _ := view(flow, nil)
	out.Recovery = purpose == challenges.PurposePasswordRecovery
	out.purpose = purpose
	out.delivery, err = s.Keys.Create(ctx, q, flow, purpose)
	return out, err
}

func resolveUser(ctx context.Context, q *sqlc.Queries, flow sqlc.AuthFlow, cmd Command) (sqlc.User, error) {
	if cmd.Action == "register" {
		user, err := users.Register(ctx, q, flow, cmd.Name)
		if err != nil {
			return sqlc.User{}, err
		}
		if cmd.Password != "" {
			err = credentials.Set(ctx, q, user.ID, cmd.Password)
		}
		return user, err
	}

	repo := users.Repository{Q: q}
	user, err := repo.ByEmail(ctx, *flow.Identifier)
	if err == nil {
		user, err = q.LockActiveIdentityUser(ctx, sqlc.LockActiveIdentityUserParams{ID: user.ID})
	}
	// Missing accounts still take the dummy password verification path.
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return sqlc.User{}, err
	}
	// Recheck the address after the user lock. Proofs issued before an account
	// change must never authorize a replacement identity at the same address.
	if user.ID != uuid.Nil && (!strings.EqualFold(user.Email, *flow.Identifier) ||
		flow.CreatedAt.Time.Before(user.CreatedAt.Time) ||
		(user.AuthValidAfter.Valid && !flow.CreatedAt.Time.After(user.AuthValidAfter.Time))) {
		return sqlc.User{}, ErrDenied
	}
	if flow.UserID != nil && *flow.UserID != user.ID {
		return sqlc.User{}, ErrDenied
	}
	return user, nil
}

func (s Service) queueCompletionEmail(ctx context.Context, tx pgx.Tx, to string, cmd Command) error {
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
