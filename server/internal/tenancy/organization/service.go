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
	return &Service{repo: repo, emails: emails}
}

func (s *Service) Create(ctx context.Context, userID uuid.UUID, req CreateRequest) (Response, error) {
	if userID == uuid.Nil {
		return Response{}, apperror.NewUnauthorized("authentication required")
	}

	name, err := normalizeRequiredString(req.Name, "name")
	if err != nil {
		return Response{}, err
	}

	if err := normalizeEmail(&req.Email); err != nil {
		return Response{}, err
	}
	org, err := s.repo.CreateWithOwner(ctx, name, req.Email, userID)
	if err != nil {
		return Response{}, apperror.NewInternal("create organization", err)
	}

	return toResponse(org, ownerRole), nil
}

func (s *Service) Get(ctx context.Context, userID, orgID uuid.UUID) (Response, error) {
	org, err := s.repo.GetByID(ctx, orgID)
	if err != nil {
		return Response{}, apperror.NewNotFound("organization not found")
	}

	member, err := s.repo.GetMember(ctx, sqlc.GetOrganizationMemberParams{OrganizationID: orgID, UserID: userID})
	if err != nil {
		return Response{}, apperror.NewNotFound("organization not found")
	}

	return toResponse(org, member.Role), nil
}

func (s *Service) Update(ctx context.Context, userID, orgID uuid.UUID, req UpdateRequest) (Response, error) {
	if req.Name == nil && req.Email == nil {
		return Response{}, apperror.NewBadRequest("name or email required")
	}
	if err := normalizeEmail(&req.Email); err != nil {
		return Response{}, err
	}
	if req.Name != nil {
		name, err := normalizeRequiredString(*req.Name, "name")
		if err != nil {
			return Response{}, err
		}
		req.Name = &name
	}

	var out Response
	err := pgx.BeginFunc(ctx, s.repo.pool, func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		org, role, err := lockManager(ctx, q, userID, orgID, req.Email != nil)
		if err != nil {
			return err
		}
		updated, err := q.UpdateOrganization(
			ctx,
			sqlc.UpdateOrganizationParams{ID: orgID, Name: req.Name, Email: req.Email},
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
		sqlc.LockActiveOrganizationMemberParams{OrganizationID: id, UserID: actor},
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
		if _, _, err := lockManager(ctx, q, userID, orgID, true); err != nil {
			return err
		}
		if err := s.queueDeletionEmail(ctx, tx, orgID); err != nil {
			return err
		}
		return q.DeleteOrganization(ctx, sqlc.DeleteOrganizationParams{ID: orgID})
	})
}

func (s *Service) List(ctx context.Context, userID uuid.UUID) ([]Response, error) {
	if userID == uuid.Nil {
		return nil, apperror.NewUnauthorized("authentication required")
	}

	orgs, err := s.repo.ListByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}

	responses := make([]Response, 0, len(orgs))
	for _, org := range orgs {
		responses = append(responses, Response{
			ID:        org.ID,
			Name:      org.Name,
			Email:     org.Email,
			Status:    org.Status,
			Role:      org.MemberRole,
			CreatedAt: pgconv.TimestamptzToTime(org.CreatedAt),
			UpdatedAt: pgconv.TimestamptzToTime(org.UpdatedAt),
		})
	}

	return responses, nil
}

func toResponse(org sqlc.Organization, role string) Response {
	return Response{
		ID:        org.ID,
		Name:      org.Name,
		Email:     org.Email,
		Status:    org.Status,
		Role:      role,
		CreatedAt: pgconv.TimestamptzToTime(org.CreatedAt),
		UpdatedAt: pgconv.TimestamptzToTime(org.UpdatedAt),
	}
}

func (s *Service) queueDeletionEmail(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	if s.emails == nil {
		return nil
	}
	recipients, err := sqlc.New(tx).ListEmailRecipients(ctx, sqlc.ListEmailRecipientsParams{
		OrganizationID: id,
	})
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	for _, recipient := range recipients {
		if _, err := s.emails.QueueTx(ctx, tx, email.Request{
			To:       recipient.Email,
			Subject:  "Your organization was deleted",
			Template: email.TemplateOrganizationDeleted,
			Data: email.Data{
				Organization: recipient.Organization,
				DetectedAt:   &now,
			},
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) Transfer(ctx context.Context, current sessions.Current, id, target uuid.UUID) error {
	actor := current.UserID
	if target == uuid.Nil || target == actor {
		return apperror.NewBadRequest("choose another active member")
	}
	return pgx.BeginFunc(ctx, s.repo.pool, func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		// Lock both accounts in UUID order before the organization and memberships.
		accounts, err := q.LockTransferUsers(ctx, sqlc.LockTransferUsersParams{ActorID: actor, RecipientID: target})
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
			sqlc.LockActiveOrganizationMemberParams{OrganizationID: id, UserID: target},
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
			{OrganizationID: id, UserID: actor, ExpectedRole: ownerRole, NewRole: adminRole},
			{OrganizationID: id, UserID: target, ExpectedRole: role, NewRole: ownerRole},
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
		now := time.Now().UTC()
		newOwner := "Review in the console"
		for _, account := range accounts {
			if account.ID == target && account.Name != nil && strings.TrimSpace(*account.Name) != "" {
				newOwner = *account.Name
			}
		}
		recipients := map[string]bool{}
		for _, address := range []string{org.Email, accounts[0].Email, accounts[1].Email} {
			key := strings.ToLower(address)
			if recipients[key] {
				continue
			}
			recipients[key] = true
			// Never disclose a member's personal details to an unverified destination.
			name := newOwner
			if strings.EqualFold(address, org.Email) {
				name = "Review in the console"
			}
			_, err = s.emails.QueueTx(ctx, tx, email.Request{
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
	})
}
