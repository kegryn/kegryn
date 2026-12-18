package credentials

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/identity/sessions"
	"github.com/kegryn/kegryn/server/internal/platform/email"
	"github.com/ulule/limiter/v3"
	"golang.org/x/crypto/argon2"
)

const current = "$argon2id$v=19$m=65536,t=3,p=1$"
const previous = "$argon2id$v=19$m=65536,t=2,p=1$"

var encoding = base64.RawStdEncoding

func Hash(password string) (string, error) {
	if err := validatePassword(password); err != nil {
		return "", err
	}
	salt := make([]byte, 16)
	rand.Read(salt)
	key := argon2.IDKey([]byte(password), salt, 3, 65536, 1, 32)
	return current + encoding.EncodeToString(salt) + "$" + encoding.EncodeToString(key), nil
}

// Accept only known profiles so stored parameters cannot exhaust resources.
// Missing credentials run the same KDF with dummy material.
func verify(hash, password string) bool {
	prefix, rounds := current, uint32(3)
	if strings.HasPrefix(hash, previous) {
		prefix, rounds = previous, 2
	}
	saltText, keyText, ok := strings.Cut(strings.TrimPrefix(hash, prefix), "$")
	salt, saltErr := encoding.DecodeString(saltText)
	expected, hashErr := encoding.DecodeString(keyText)
	valid := ok && strings.HasPrefix(hash, prefix) &&
		saltErr == nil && len(salt) == 16 &&
		hashErr == nil && len(expected) == 32
	if !valid {
		salt = make([]byte, 16)
		expected = make([]byte, 32)
	}
	got := argon2.IDKey([]byte(password), salt, rounds, 65536, 1, 32)
	return subtle.ConstantTimeCompare(got, expected) == 1 && valid
}

func Authenticate(ctx context.Context, q *sqlc.Queries, id uuid.UUID, password string) error {
	existing, err := lockPassword(ctx, q, id)
	if err != nil {
		return err
	}
	if !verify(existing, password) || id == uuid.Nil {
		return ErrInvalidCredentials
	}
	if strings.HasPrefix(existing, previous) {
		h, err := Hash(password)
		if err != nil {
			return err
		}
		return save(ctx, q, id, existing, h)
	}
	return nil
}

func Set(ctx context.Context, q *sqlc.Queries, id uuid.UUID, password string) error {
	h, err := Hash(password)
	if err != nil {
		return err
	}
	existing, err := lockPassword(ctx, q, id)
	if err != nil {
		return err
	}
	return save(ctx, q, id, existing, h)
}

type Service struct {
	Emails     *email.Service
	Repository sessions.Repository
	Store      limiter.Store
}

func (s Service) List(ctx context.Context, current sessions.Current) (Methods, error) {
	methods := Methods{EmailOTP: true}
	err := s.Repository.WithCurrent(ctx, current, func(tx pgx.Tx, account sessions.Account) error {
		q := sqlc.New(tx)
		_, err := q.GetUserCredential(ctx, sqlc.GetUserCredentialParams{UserID: account.User.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		methods.Password = err == nil
		return err
	})
	return methods, err
}

func (s Service) SetPassword(
	ctx context.Context,
	current sessions.Current,
	input PasswordInput,
	create bool,
) (string, error) {
	if err := validatePassword(input.Password); err != nil {
		return "", err
	}
	rate := limiter.Rate{Period: 10 * time.Minute, Limit: 10}
	budget, err := limiter.New(s.Store, rate).
		Get(ctx, "identity:password-change:"+current.UserID.String())
	if err != nil {
		return "", err
	}
	if budget.Reached {
		return "", ErrLimited
	}

	var token string
	err = s.Repository.WithCurrent(ctx, current, func(tx pgx.Tx, account sessions.Account) error {
		q := sqlc.New(tx)
		active := account.Session
		existing, err := lockPassword(ctx, q, account.User.ID)
		if err != nil {
			return err
		}
		if create != (existing == "") {
			return ErrConflict
		}

		action := "identity.password.changed"
		if create {
			action = "identity.password.created"
			if active.AuthenticationMethod != "email_otp" ||
				time.Since(active.AuthenticatedAt.Time) > 10*time.Minute {
				return ErrRecentProofRequired
			}
		} else if !verify(existing, input.CurrentPassword) {
			return ErrInvalidCredentials
		}

		hash, err := Hash(input.Password)
		if err != nil {
			return err
		}
		if err := save(ctx, q, account.User.ID, existing, hash); err != nil {
			return err
		}
		if err := sessions.RevokeAll(ctx, q, account.User.ID); err != nil {
			return err
		}
		token, err = sessions.Issue(ctx, q, account.User.ID, active.AuthenticationMethod)
		if err != nil {
			return err
		}
		if err := q.AuditIdentity(ctx, sqlc.AuditIdentityParams{UserID: account.User.ID, Action: action}); err != nil {
			return err
		}
		return s.queuePasswordEmail(ctx, tx, account.User.Email, create)
	})
	if err != nil {
		return "", err
	}
	return token, nil
}

func (s Service) queuePasswordEmail(ctx context.Context, tx pgx.Tx, to string, create bool) error {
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
