package organization

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/pgconv"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/identity/sessions"
	"github.com/kegryn/kegryn/server/internal/platform/email"
	"github.com/kegryn/kegryn/server/pkg/apperror"
)

const (
	ownerRole = "owner"
	adminRole = "admin"
)

type Service struct {
	emails *email.Service
	repo   *Repository
}

func NewService(repo *Repository, emails *email.Service) *Service {
	return &Service{
		repo:   repo,
		emails: emails,
	}
}

func (s *Service) Create(
	ctx context.Context,
	userID uuid.UUID,
	req CreateOrganization,
) (Organization, error) {
	if userID == uuid.Nil {
		return Organization{}, apperror.NewUnauthorized("authentication required")
	}

	name, err := normalizeName(req.Name)
	if err != nil {
		return Organization{}, err
	}

	address, err := normalizeEmail(req.Email)
	if err != nil {
		return Organization{}, err
	}
	org, err := s.repo.CreateWithOwner(ctx, name, address, userID)
	if err != nil {
		return Organization{}, apperror.NewInternal("create organization", err)
	}

	return toResponse(org, ownerRole), nil
}

func (s *Service) Get(ctx context.Context, userID, orgID uuid.UUID) (Organization, error) {
	row, err := s.repo.GetForMember(ctx, orgID, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Organization{}, apperror.NewNotFound("organization not found")
	}
	if err != nil {
		return Organization{}, err
	}
	return toResponse(row.Organization, row.MemberRole), nil
}

func (s *Service) Update(
	ctx context.Context,
	userID, orgID uuid.UUID,
	req UpdateOrganization,
) (Organization, error) {
	if req.Name == nil && req.Email == nil {
		return Organization{}, apperror.NewBadRequest("name or email required")
	}
	address, err := normalizeEmail(req.Email)
	if err != nil {
		return Organization{}, err
	}
	if req.Name != nil {
		name, err := normalizeName(*req.Name)
		if err != nil {
			return Organization{}, err
		}
		req.Name = &name
	}

	var out Organization
	err = pgx.BeginFunc(ctx, s.repo.pool, func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		org, role, err := lockManager(ctx, q, userID, orgID, address != nil)
		if err != nil {
			return err
		}
		updated, err := q.UpdateOrganization(
			ctx,
			sqlc.UpdateOrganizationParams{
				ID:    orgID,
				Name:  req.Name,
				Email: address,
			},
		)
		if err != nil {
			return err
		}
		out = toResponse(updated, role)
		if org.Email == updated.Email {
			return nil
		}
		if err = q.AuditOrganizationChange(ctx, sqlc.AuditOrganizationChangeParams{
			OrganizationID: &orgID,
			ActorID:        &userID,
			Action:         "organization.email.changed",
			TargetType:     "organization",
			TargetID:       orgID,
		}); err != nil {
			return err
		}
		now := time.Now().UTC()
		_, err = s.emails.QueueTx(ctx, tx, email.Request{
			To:       org.Email,
			Subject:  "Your organization email changed",
			Template: email.TemplateSecurityAlert,
			Data: email.Data{
				Organization: org.Name,
				DetectedAt:   &now,
				Event:        "Organization email changed",
				SecurityURL:  s.emails.ConsoleURL(),
			},
		})
		return err
	})
	return out, err
}

func lockManager(
	ctx context.Context,
	q *sqlc.Queries,
	actor, id uuid.UUID,
	ownerOnly bool,
) (sqlc.Organization, string, error) {
	org, err := q.LockOrganization(ctx, sqlc.LockOrganizationParams{ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return org, "", apperror.NewNotFound("organization not found")
	}
	if err != nil {
		return org, "", err
	}
	role, err := q.LockActiveOrganizationMember(
		ctx,
		sqlc.LockActiveOrganizationMemberParams{
			OrganizationID: id,
			UserID:         actor,
		},
	)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return org, "", err
	}
	if role != ownerRole && (ownerOnly || role != adminRole) {
		return org, "", apperror.NewForbidden("organization role does not permit this action")
	}
	return org, role, nil
}

func (s *Service) Delete(ctx context.Context, userID, orgID uuid.UUID) error {
	return pgx.BeginFunc(ctx, s.repo.pool, func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		org, _, err := lockManager(ctx, q, userID, orgID, true)
		if err != nil {
			return err
		}
		if err := s.queueDeletionEmail(ctx, tx, org); err != nil {
			return err
		}
		return q.DeleteOrganization(ctx, sqlc.DeleteOrganizationParams{ID: orgID})
	})
}

func (s *Service) List(ctx context.Context, userID uuid.UUID) ([]Organization, error) {
	if userID == uuid.Nil {
		return nil, apperror.NewUnauthorized("authentication required")
	}

	orgs, err := s.repo.ListByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}

	responses := make([]Organization, 0, len(orgs))
	for _, org := range orgs {
		responses = append(responses, toResponse(org.Organization, org.MemberRole))
	}

	return responses, nil
}

func toResponse(org sqlc.Organization, role string) Organization {
	return Organization{
		ID:        org.ID,
		Name:      org.Name,
		Email:     org.Email,
		Status:    org.Status,
		Role:      role,
		CreatedAt: pgconv.TimestamptzToTime(org.CreatedAt),
		UpdatedAt: pgconv.TimestamptzToTime(org.UpdatedAt),
	}
}

func (s *Service) queueDeletionEmail(ctx context.Context, tx pgx.Tx, org sqlc.Organization) error {
	if s.emails == nil {
		return nil
	}
	now := time.Now().UTC()
	_, err := s.emails.QueueTx(ctx, tx, email.Request{
		To:       org.Email,
		Subject:  "Your organization was deleted",
		Template: email.TemplateOrganizationDeleted,
		Data: email.Data{
			Organization: org.Name,
			DetectedAt:   &now,
		},
	})
	return err
}

func (s *Service) Transfer(ctx context.Context, current sessions.Current, id, target uuid.UUID) error {
	actor := current.UserID
	if target == uuid.Nil || target == actor {
		return apperror.NewBadRequest("choose another active member")
	}
	return pgx.BeginFunc(ctx, s.repo.pool, func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		// Lock both accounts in UUID order before the organization and memberships.
		accounts, err := q.LockTransferUsers(ctx, sqlc.LockTransferUsersParams{
			ActorID:     actor,
			RecipientID: target,
		})
		if err != nil {
			return err
		}
		if len(accounts) != 2 {
			return apperror.NewForbidden("verified active accounts required")
		}
		org, _, err := lockManager(ctx, q, actor, id, true)
		if err != nil {
			return err
		}
		role, err := q.LockActiveOrganizationMember(
			ctx,
			sqlc.LockActiveOrganizationMemberParams{
				OrganizationID: id,
				UserID:         target,
			},
		)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperror.NewConflict("recipient must be an active member")
		}
		if err != nil {
			return err
		}
		session, err := q.ResolveUserSession(
			ctx,
			sqlc.ResolveUserSessionParams{TokenHash: sessions.Digest(current.Token)},
		)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if session.ID != current.SessionID || session.UserID != actor || !sessions.Recent(session) {
			return apperror.NewForbidden("recent authentication required")
		}
		for _, change := range []sqlc.SetOwnershipRoleParams{
			{
				OrganizationID: id,
				UserID:         actor,
				ExpectedRole:   ownerRole,
				NewRole:        adminRole,
			},
			{
				OrganizationID: id,
				UserID:         target,
				ExpectedRole:   role,
				NewRole:        ownerRole,
			},
		} {
			n, err := q.SetOwnershipRole(ctx, change)
			if err != nil {
				return err
			}
			if n != 1 {
				return apperror.NewConflict("membership changed")
			}
		}
		if err = q.AuditOrganizationChange(ctx, sqlc.AuditOrganizationChangeParams{
			OrganizationID: &id,
			ActorID:        &actor,
			Action:         "organization.ownership.transferred",
			TargetType:     "user",
			TargetID:       target,
		}); err != nil {
			return err
		}
		return s.queueTransferEmails(ctx, tx, org, accounts, target)
	})
}

func (s *Service) queueTransferEmails(
	ctx context.Context,
	tx pgx.Tx,
	org sqlc.Organization,
	accounts []sqlc.LockTransferUsersRow,
	target uuid.UUID,
) error {
	const privateName = "Review in the console"
	now := time.Now().UTC()
	newOwner := privateName
	addresses := []string{org.Email}
	for _, account := range accounts {
		if account.ID == target && account.Name != nil && strings.TrimSpace(*account.Name) != "" {
			newOwner = *account.Name
		}
		// Both users have unique emails. Keep only the redacted copy for a shared address.
		if !strings.EqualFold(account.Email, org.Email) {
			addresses = append(addresses, account.Email)
		}
	}

	for _, address := range addresses {
		name := newOwner
		if address == org.Email {
			name = privateName
		}
		_, err := s.emails.QueueTx(ctx, tx, email.Request{
			To:       address,
			Subject:  "Organization ownership transferred",
			Template: email.TemplateOwnershipTransferred,
			Data: email.Data{
				Organization: org.Name,
				Name:         name,
				DetectedAt:   &now,
				ConsoleURL:   s.emails.ConsoleURL(),
			},
		})
		if err != nil {
			return err
		}
	}
	return nil
}
