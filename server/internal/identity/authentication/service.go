package authentication

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/identity/challenges"
	"github.com/kegryn/kegryn/server/internal/identity/credentials"
	"github.com/kegryn/kegryn/server/internal/identity/recovery"
	"github.com/kegryn/kegryn/server/internal/identity/session"
	"github.com/kegryn/kegryn/server/internal/identity/users"
	"github.com/kegryn/kegryn/server/internal/platform/email"
	"github.com/ulule/limiter/v3"
)

type Mailer interface {
	Send(context.Context, string, string, string) (string, error)
}

type Service struct {
	DB       *pgxpool.Pool
	Keys     challenges.Keys
	Redirect string
	Mail     Mailer
	Store    limiter.Store
}

func (s Service) Execute(ctx context.Context, token string, cmd Command) (Result, error) {
	var out Result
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
		case "exchange":
			out, err = s.exchange(ctx, q, token, cmd)
		default:
			if err = s.checkBudget(ctx, q, token, cmd); err != nil {
				return err
			}
			out, err = s.advance(ctx, q, token, cmd)
		}
		return err
	})
	if err != nil {
		return Result{}, err
	}
	if out.delivery != "" {
		html, err := email.NewRenderer().VerificationCode(out.delivery)
		if err != nil {
			return Result{}, ErrDelivery
		}
		if _, err = s.Mail.Send(ctx, *out.Email, "Your Kegryn verification code", html); err != nil {
			return Result{}, ErrDelivery
		}
	}
	return out, nil
}

func view(flow sqlc.AuthFlow, err error) (Result, error) {
	return Result{State: flow.State, Version: flow.Version, Email: flow.Identifier}, err
}

func proof(token string) string {
	d := sha256.Sum256([]byte(token))
	return base64.RawURLEncoding.EncodeToString(d[:])
}

// Lock order: flow, user, challenge or credential, exchange, sessions.
// All operations here use the same transaction. An invalid OTP returns a
// rejected result with no error so its attempt survives commit.
func (s Service) advance(ctx context.Context, q *sqlc.Queries, token string, cmd Command) (Result, error) {
	var out Result
	key := session.Digest(token)
	flow, err := q.LockActiveAuthFlow(ctx, sqlc.LockActiveAuthFlowParams{TokenHash: key})
	if err != nil || flow.Version != cmd.Version {
		return out, ErrDenied
	}

	var previousPurpose challenges.Purpose
	// Resend inherits the purpose of the previous challenge under the flow lock.
	if cmd.Action == "resend" {
		if flow.State != StateEmailVerification {
			return out, ErrDenied
		}
		purpose, err := q.GetResendPurpose(ctx, sqlc.GetResendPurposeParams{
			FlowID:      flow.ID,
			FlowVersion: flow.Version,
		})
		if err != nil {
			return out, ErrDenied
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
		return out, ErrDenied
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
		return s.complete(ctx, q, token, flow, user.ID, cmd)
	case "reset":
		if err = recovery.Reset(ctx, q, flow, cmd.Password); err != nil {
			return out, err
		}
	case "authenticate":
		if flow.State != StatePassword {
			return out, ErrDenied
		}
		err = credentials.Authenticate(ctx, q, user.ID, cmd.Password)
		if err != nil || !user.EmailVerifiedAt.Valid {
			return out, ErrDenied
		}
		next = StatePassword
	case "verify":
		if flow.State != StateEmailVerification {
			return out, ErrDenied
		}
		purpose, valid, err := s.Keys.Verify(ctx, q, flow, cmd.Code)
		if err != nil {
			return out, err
		}
		if !valid {
			return Result{State: "rejected"}, nil
		}
		switch purpose {
		case challenges.PurposeEmailVerification:
			if id != nil {
				return out, ErrDenied
			}
			next = StateRegistration
		case challenges.PurposeEmailLogin, challenges.PurposePasswordRecovery:
			if id == nil {
				return Result{State: "rejected"}, nil
			}
			if _, err = q.MarkIdentityUserEmailVerified(
				ctx,
				sqlc.MarkIdentityUserEmailVerifiedParams{ID: *id, Email: *flow.Identifier},
			); err != nil {
				return out, err
			}
			next = StateEmailVerification
			if purpose == challenges.PurposePasswordRecovery {
				next = StateRecovery
			}
		default:
			return out, ErrDenied
		}
	default:
		return out, ErrDenied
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
		return Result{}, ErrDenied
	}
	return s.complete(ctx, q, token, flow, *id, cmd)
}

func (s Service) complete(
	ctx context.Context,
	q *sqlc.Queries,
	token string,
	flow sqlc.AuthFlow,
	id uuid.UUID,
	cmd Command,
) (Result, error) {
	if id == uuid.Nil || flow.Method == nil {
		return Result{}, ErrDenied
	}
	flow, err := q.CompleteVerifiedAuthFlow(ctx, sqlc.CompleteVerifiedAuthFlowParams{
		ID:              flow.ID,
		ExpectedVersion: flow.Version,
		UserID:          &id,
	})
	if err != nil {
		return Result{}, err
	}
	if err = q.AuditIdentity(
		ctx,
		sqlc.AuditIdentityParams{UserID: id, Action: "identity." + cmd.Action},
	); err != nil {
		return Result{}, err
	}
	out, _ := view(flow, nil)
	if cmd.RedirectURI == "" {
		out.Session, err = session.Issue(ctx, q, id, *flow.Method)
		return out, err
	}
	if cmd.RedirectURI != s.Redirect {
		return Result{}, ErrDenied
	}
	out.Exchange = session.Token()
	expiry := time.Now().Add(time.Minute)
	if expiry.After(flow.ExpiresAt.Time) {
		expiry = flow.ExpiresAt.Time
	}
	_, err = q.CreateAuthExchangeCode(
		ctx,
		sqlc.CreateAuthExchangeCodeParams{
			FlowID:        flow.ID,
			CodeHash:      session.Digest(out.Exchange),
			CodeChallenge: proof(token),
			RedirectUri:   s.Redirect,
			ExpiresAt:     session.Timestamp(expiry),
		},
	)
	return out, err
}

func (s Service) selectMethod(
	ctx context.Context,
	q *sqlc.Queries,
	flow sqlc.AuthFlow,
	action string,
	purpose challenges.Purpose,
) (Result, error) {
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
		return Result{}, err
	}
	if recent {
		return Result{}, ErrLimited
	}
	switch action {
	case "otp":
		_, err = (users.Repository{Q: q}).ByEmail(ctx, *flow.Identifier)
		if errors.Is(err, pgx.ErrNoRows) {
			purpose = challenges.PurposeEmailVerification
		} else if err != nil {
			return Result{}, err
		} else {
			purpose = challenges.PurposeEmailLogin
		}
	case "recover":
		purpose = challenges.PurposePasswordRecovery
	}
	out, _ := view(flow, nil)
	out.Recovery = purpose == challenges.PurposePasswordRecovery
	out.delivery, err = s.Keys.Create(ctx, q, flow, purpose)
	return out, err
}

func (s Service) exchange(ctx context.Context, q *sqlc.Queries, token string, cmd Command) (Result, error) {
	if token == "" || cmd.RedirectURI != s.Redirect {
		return Result{}, ErrDenied
	}
	hash := session.Digest(cmd.Code)
	owner, err := q.ExchangeOwner(ctx, sqlc.ExchangeOwnerParams{CodeHash: hash})
	if err != nil || owner.Method == nil {
		return Result{}, ErrDenied
	}
	if _, err = q.LockActiveIdentityUser(
		ctx,
		sqlc.LockActiveIdentityUserParams{ID: owner.UserID},
	); err != nil {
		return Result{}, err
	}
	_, err = q.ConsumeAuthExchangeCode(
		ctx,
		sqlc.ConsumeAuthExchangeCodeParams{
			CodeHash:      hash,
			CodeChallenge: proof(token),
			RedirectUri:   s.Redirect,
		},
	)
	if err != nil {
		return Result{}, err
	}
	sessionToken, err := session.Issue(ctx, q, owner.UserID, *owner.Method)
	return Result{State: "completed", Session: sessionToken}, err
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
	if flow.UserID != nil && *flow.UserID != user.ID {
		return sqlc.User{}, ErrDenied
	}
	return user, nil
}
