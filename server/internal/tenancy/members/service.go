package members

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/database/pgconv"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/platform/email"
	"github.com/kegryn/kegryn/server/pkg/apperror"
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

func (s *Service) Add(
	ctx context.Context,
	requesterID, organizationID uuid.UUID,
	req CreateRequest,
) (sqlc.OrganizationMember, error) {
	if err := s.requireAdmin(ctx, requesterID, organizationID); err != nil {
		return sqlc.OrganizationMember{}, err
	}
	if err := validateUserID(req.UserID, "user_id"); err != nil {
		return sqlc.OrganizationMember{}, err
	}

	role, err := normalizeRole(req.Role)
	if err != nil {
		return sqlc.OrganizationMember{}, err
	}
	if role == roleOwner {
		return sqlc.OrganizationMember{}, apperror.NewConflict(
			"organization owner must be transferred explicitly",
		)
	}

	member, err := s.repo.Add(ctx, sqlc.AddOrganizationMemberParams{
		OrganizationID: organizationID,
		UserID:         req.UserID,
		Role:           role,
		ActorUserID:    requesterID,
	})
	if err != nil {
		if errors.Is(err, entitlements.ErrSeatLimit) {
			return sqlc.OrganizationMember{}, apperror.NewConflict(err.Error())
		}
		if errors.Is(err, entitlements.ErrDenied) {
			return sqlc.OrganizationMember{}, apperror.NewForbidden("organization unavailable")
		}
		if isUniqueViolation(err) {
			return sqlc.OrganizationMember{}, apperror.NewConflict("organization member already exists")
		}
		return sqlc.OrganizationMember{}, apperror.NewNotFound("user not found")
	}

	return member, nil
}

func (s *Service) Get(
	ctx context.Context,
	requesterID, organizationID, memberID uuid.UUID,
) (sqlc.OrganizationMember, error) {
	if _, err := s.requireMember(ctx, requesterID, organizationID); err != nil {
		return sqlc.OrganizationMember{}, err
	}
	if err := validateUserID(memberID, "user_id"); err != nil {
		return sqlc.OrganizationMember{}, err
	}

	member, err := s.repo.Get(
		ctx,
		sqlc.GetOrganizationMemberParams{
			OrganizationID: organizationID,
			UserID:         memberID,
		},
	)
	if err != nil {
		return sqlc.OrganizationMember{}, apperror.NewNotFound("organization member not found")
	}

	return member, nil
}

func (s *Service) List(
	ctx context.Context,
	requesterID, organizationID uuid.UUID,
	req ListRequest,
) ([]sqlc.OrganizationMember, error) {
	if _, err := s.requireMember(ctx, requesterID, organizationID); err != nil {
		return nil, err
	}

	return s.repo.ListByOrganizationID(ctx, organizationID, req)
}

func (s *Service) Update(
	ctx context.Context,
	requesterID, organizationID, memberID uuid.UUID,
	req UpdateRequest,
) (sqlc.OrganizationMember, error) {
	if err := s.requireAdmin(ctx, requesterID, organizationID); err != nil {
		return sqlc.OrganizationMember{}, err
	}
	if err := validateUserID(memberID, "user_id"); err != nil {
		return sqlc.OrganizationMember{}, err
	}

	role, err := normalizeRole(req.Role)
	if err != nil {
		return sqlc.OrganizationMember{}, err
	}
	if role == roleOwner {
		return sqlc.OrganizationMember{}, apperror.NewConflict(
			"organization owner must be transferred explicitly",
		)
	}

	var member sqlc.OrganizationMember
	err = pgx.BeginFunc(ctx, s.repo.pool, func(tx pgx.Tx) error {
		previous, err := s.repo.lockRole(ctx, tx, organizationID, memberID)
		if err != nil {
			return err
		}
		if previous == roleOwner {
			return apperror.NewConflict("organization owner cannot be demoted")
		}
		member, err = sqlc.New(tx).UpdateMemberRole(ctx, sqlc.UpdateMemberRoleParams{
			OrganizationID: organizationID,
			UserID:         memberID,
			Role:           role,
			ActorUserID:    requesterID,
		})
		if err != nil || previous == member.Role {
			return err
		}
		return s.queueMembershipEmail(ctx, tx, organizationID, memberID, member.Role)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return sqlc.OrganizationMember{}, apperror.NewNotFound("organization member not found")
	}
	return member, err
}

func (s *Service) Delete(ctx context.Context, requesterID, organizationID, memberID uuid.UUID) error {
	if err := s.requireAdmin(ctx, requesterID, organizationID); err != nil {
		return err
	}
	if err := validateUserID(memberID, "user_id"); err != nil {
		return err
	}

	err := pgx.BeginFunc(ctx, s.repo.pool, func(tx pgx.Tx) error {
		role, err := s.repo.lockRole(ctx, tx, organizationID, memberID)
		if err != nil {
			return err
		}
		if role == roleOwner {
			return apperror.NewConflict("organization owner cannot be removed")
		}
		// Resolve the recipient while the membership is still active.
		if err := s.queueMembershipEmail(ctx, tx, organizationID, memberID, ""); err != nil {
			return err
		}
		n, err := sqlc.New(tx).DisableOrganizationMember(ctx, sqlc.DisableOrganizationMemberParams{
			OrganizationID: organizationID,
			UserID:         memberID,
			ActorUserID:    requesterID,
		})
		if err == nil && n == 0 {
			return pgx.ErrNoRows
		}
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.NewNotFound("organization member not found")
	}
	return err
}

func (s *Service) requireMember(
	ctx context.Context, requesterID, organizationID uuid.UUID,
) (sqlc.OrganizationMember, error) {
	if err := validateUserID(requesterID, "requester_id"); err != nil {
		return sqlc.OrganizationMember{}, apperror.NewUnauthorized("authentication required")
	}
	if err := validateOrganizationID(organizationID); err != nil {
		return sqlc.OrganizationMember{}, err
	}

	member, err := s.repo.Get(
		ctx,
		sqlc.GetOrganizationMemberParams{
			OrganizationID: organizationID,
			UserID:         requesterID,
		},
	)
	if err != nil {
		return sqlc.OrganizationMember{}, apperror.NewNotFound("organization not found")
	}
	return member, nil
}

func (s *Service) requireAdmin(ctx context.Context, requesterID, organizationID uuid.UUID) error {
	member, err := s.requireMember(ctx, requesterID, organizationID)
	if err != nil {
		return err
	}
	if member.Role != roleOwner && member.Role != roleAdmin {
		return apperror.NewForbidden("organization owner or admin role required")
	}

	return nil
}

func toResponse(member sqlc.OrganizationMember) Response {
	return Response{
		UserID:    member.UserID,
		Role:      member.Role,
		Status:    member.Status,
		CreatedAt: pgconv.TimestamptzToTime(member.CreatedAt),
		UpdatedAt: pgconv.TimestamptzToTime(member.UpdatedAt),
	}
}

func toResponses(members []sqlc.OrganizationMember) []Response {
	responses := make([]Response, 0, len(members))
	for _, member := range members {
		responses = append(responses, toResponse(member))
	}
	return responses
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func (s *Service) queueMembershipEmail(
	ctx context.Context,
	tx pgx.Tx,
	org, user uuid.UUID,
	role string,
) error {
	if s.emails == nil {
		return nil
	}
	subject, template := "Your organization access ended", email.TemplateMemberRemoved
	if role != "" {
		subject, template = "Your organization role changed", email.TemplateRoleChanged
	}
	recipient, err := sqlc.New(tx).
		GetMemberEmailRecipient(ctx, sqlc.GetMemberEmailRecipientParams{
			OrganizationID: org,
			UserID:         user,
		})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	_, err = s.emails.QueueTx(ctx, tx, email.Request{
		To:       recipient.Email,
		Subject:  subject,
		Template: template,
		Data: email.Data{
			Organization: recipient.Organization,
			DetectedAt:   &now,
			Role:         role,
			ConsoleURL:   s.emails.ConsoleURL(),
		},
	})
	return err
}
