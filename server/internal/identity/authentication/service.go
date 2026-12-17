package authentication

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/identity/challenges"
	"github.com/kegryn/kegryn/server/internal/identity/credentials"
	"github.com/kegryn/kegryn/server/internal/identity/recovery"
	"github.com/kegryn/kegryn/server/internal/identity/sessions"
	"github.com/kegryn/kegryn/server/internal/identity/users"
)

const TTL = 15 * time.Minute

func view(f sqlc.AuthFlow, e error) (Result, error) {
	return Result{State: f.State, Version: f.Version, Email: f.Identifier}, e
}

func proof(token string) string {
	d := sha256.Sum256([]byte(token))
	return base64.RawURLEncoding.EncodeToString(d[:])
}

func (s Service) Start(ctx context.Context, q *sqlc.Queries, token string) (Result, error) {
	return view(q.CreateAuthFlow(ctx, sqlc.CreateAuthFlowParams{ID: uuid.New(), TokenHash: sessions.Digest(token), ExpiresAt: sessions.Timestamp(time.Now().Add(TTL))}))
}

// Lock order: flow, user, challenge or credential, exchange, sessions.
// All operations here use the same transaction. An invalid OTP returns a
// rejected result with no error so its attempt survives commit.
func (s Service) Advance(ctx context.Context, q *sqlc.Queries, token string, c Command) (Result, error) {
	var out Result
	key := sessions.Digest(token)
	f, e := q.LockActiveAuthFlow(ctx, sqlc.LockActiveAuthFlowParams{TokenHash: key})
	if e != nil || f.Version != c.Version {
		return out, ErrDenied
	}
	if c.Action == "identify" || c.Action == "cancel" || c.Action == "password" || c.Action == "otp" || c.Action == "recover" {
		if _, e = q.RevokeAuthFlowChallenges(ctx, sqlc.RevokeAuthFlowChallengesParams{FlowID: f.ID}); e != nil {
			return out, e
		}
	}
	switch c.Action {
	case "identify":
		email, e := users.Normalize(c.Email)
		if e != nil {
			return out, e
		}
		return view(q.IdentifyAuthFlow(ctx, sqlc.IdentifyAuthFlowParams{Identifier: &email, TokenHash: key, ExpectedVersion: f.Version}))
	case "cancel":
		return view(q.CancelAuthFlow(ctx, sqlc.CancelAuthFlowParams{TokenHash: key, ExpectedVersion: f.Version}))
	case "password", "otp", "recover":
		return s.selectMethod(ctx, q, f, c.Action)
	}
	if f.Identifier == nil {
		return out, ErrDenied
	}
	us := users.Service{Q: q}
	var u sqlc.User
	if c.Action == "register" {
		u, e = us.Register(ctx, f, c.Name)
		if e != nil {
			return out, e
		}
		if c.Password != "" {
			if e = credentials.Set(ctx, q, u.ID, c.Password); e != nil {
				return out, e
			}
		}
	} else {
		u, e = us.ByEmail(ctx, *f.Identifier)
		if e == nil {
			u, e = q.LockActiveIdentityUser(ctx, sqlc.LockActiveIdentityUserParams{ID: u.ID})
		}
		if e != nil && !errors.Is(e, pgx.ErrNoRows) {
			return out, e
		}
		if f.UserID != nil && *f.UserID != u.ID {
			return out, ErrDenied
		}
	}
	var next string
	var id *uuid.UUID
	if u.ID != uuid.Nil {
		id = &u.ID
	}
	switch c.Action {
	case "register":
	case "reset":
		if e = recovery.Reset(ctx, q, f, c.Password); e != nil {
			return out, e
		}
	case "authenticate":
		if f.State != "password" {
			return out, ErrDenied
		}
		if e = credentials.Authenticate(ctx, q, u.ID, c.Password); e != nil || !u.EmailVerifiedAt.Valid {
			return out, ErrDenied
		}
		next = "password"
	case "verify":
		if f.State != "email_verification" {
			return out, ErrDenied
		}
		purpose, valid, e := s.Keys.Verify(ctx, q, f, c.Code)
		if e != nil {
			return out, e
		}
		if !valid {
			return Result{State: "rejected"}, nil
		}
		switch purpose {
		case challenges.PurposeEmailVerification:
			if id != nil {
				return out, ErrDenied
			}
			next = "registration"
		case challenges.PurposeEmailLogin, challenges.PurposePasswordRecovery:
			if id == nil {
				return Result{State: "rejected"}, nil
			}
			if _, e = q.MarkIdentityUserEmailVerified(ctx, sqlc.MarkIdentityUserEmailVerifiedParams{ID: *id, Email: *f.Identifier}); e != nil {
				return out, e
			}
			next = "email_verification"
			if purpose == challenges.PurposePasswordRecovery {
				next = "recovery"
			}
		default:
			return out, ErrDenied
		}
	default:
		return out, ErrDenied
	}
	if next != "" {
		f, e = q.MarkAuthFlowVerified(ctx, sqlc.MarkAuthFlowVerifiedParams{ID: f.ID, ExpectedVersion: f.Version, ExpectedState: f.State, UserID: id, NextState: next})
		if e != nil || next == "registration" || next == "recovery" {
			return view(f, e)
		}
	}
	f, e = q.CompleteVerifiedAuthFlow(ctx, sqlc.CompleteVerifiedAuthFlowParams{ID: f.ID, ExpectedVersion: f.Version, UserID: id})
	if e != nil {
		return out, e
	}
	if e = q.AuditIdentity(ctx, sqlc.AuditIdentityParams{UserID: *id, Action: "identity." + c.Action}); e != nil {
		return out, e
	}
	out, _ = view(f, nil)
	if c.RedirectURI == "" {
		out.Session, e = (sessions.Service{Q: q}).Issue(ctx, *id, *f.Method)
		return out, e
	}
	if c.RedirectURI != s.Redirect {
		return Result{}, ErrDenied
	}
	out.Exchange = sessions.Token()
	expiry := time.Now().Add(time.Minute)
	if expiry.After(f.ExpiresAt.Time) {
		expiry = f.ExpiresAt.Time
	}
	_, e = q.CreateAuthExchangeCode(ctx, sqlc.CreateAuthExchangeCodeParams{FlowID: f.ID, CodeHash: sessions.Digest(out.Exchange), CodeChallenge: proof(token), RedirectUri: s.Redirect, ExpiresAt: sessions.Timestamp(expiry)})
	return out, e
}

func (s Service) selectMethod(ctx context.Context, q *sqlc.Queries, f sqlc.AuthFlow, action string) (Result, error) {
	method := "email_otp"
	if action == "password" {
		method = "password"
	}
	f, e := q.SelectAuthFlowMethod(ctx, sqlc.SelectAuthFlowMethodParams{TokenHash: f.TokenHash, ExpectedVersion: f.Version, Method: &method})
	if e != nil || method == "password" {
		return view(f, e)
	}
	recent, e := q.RecentlySent(ctx, sqlc.RecentlySentParams{FlowID: f.ID})
	if e != nil {
		return Result{}, e
	}
	if recent {
		return Result{}, ErrLimited
	}
	_, e = (users.Service{Q: q}).ByEmail(ctx, *f.Identifier)
	purpose := challenges.PurposeEmailLogin
	if errors.Is(e, pgx.ErrNoRows) {
		purpose = challenges.PurposeEmailVerification
	} else if e != nil {
		return Result{}, e
	}
	if action == "recover" {
		purpose = challenges.PurposePasswordRecovery
	}
	out, _ := view(f, nil)
	out.Recovery = action == "recover"
	out.delivery, e = s.Keys.Create(ctx, q, f, purpose)
	return out, e
}

func (s Service) Exchange(ctx context.Context, q *sqlc.Queries, token string, c Command) (Result, error) {
	if token == "" || c.RedirectURI != s.Redirect {
		return Result{}, ErrDenied
	}
	hash := sessions.Digest(c.Code)
	owner, e := q.ExchangeOwner(ctx, sqlc.ExchangeOwnerParams{CodeHash: hash})
	if e != nil || owner.Method == nil {
		return Result{}, ErrDenied
	}
	if _, e = q.LockActiveIdentityUser(ctx, sqlc.LockActiveIdentityUserParams{ID: owner.UserID}); e != nil {
		return Result{}, e
	}
	_, e = q.ConsumeAuthExchangeCode(ctx, sqlc.ConsumeAuthExchangeCodeParams{CodeHash: hash, CodeChallenge: proof(token), RedirectUri: s.Redirect})
	if e != nil {
		return Result{}, e
	}
	session, e := (sessions.Service{Q: q}).Issue(ctx, owner.UserID, *owner.Method)
	return Result{State: "completed", Session: session}, e
}
