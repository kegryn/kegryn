package organization

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/pgconv"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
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

	org, err := s.repo.CreateWithOwner(ctx, name, userID)
	if err != nil {
		return Response{}, apperror.NewInternal("create organization", err)
	}

	return toResponse(org, ownerRole), nil
}

func (s *Service) Get(ctx context.Context, userID, orgID uuid.UUID) (Response, error) {
	if err := s.requireMember(ctx, userID, orgID); err != nil {
		return Response{}, err
	}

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
	member, err := s.requireRole(ctx, userID, orgID, ownerRole, adminRole)
	if err != nil {
		return Response{}, err
	}

	if req.Name != nil {
		name, err := normalizeRequiredString(*req.Name, "name")
		if err != nil {
			return Response{}, err
		}
		req.Name = &name
	}

	org, err := s.repo.Update(ctx, sqlc.UpdateOrganizationParams{ID: orgID, Name: req.Name})
	if err != nil {
		return Response{}, apperror.NewNotFound("organization not found")
	}

	return toResponse(org, member.Role), nil
}

func (s *Service) Delete(ctx context.Context, userID, orgID uuid.UUID) error {
	if _, err := s.requireRole(ctx, userID, orgID, ownerRole); err != nil {
		return err
	}

	return pgx.BeginFunc(ctx, s.repo.pool, func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		if _, err := q.LockOrganizationForDeletion(ctx, sqlc.LockOrganizationForDeletionParams{ID: orgID}); err != nil {
			return err
		}
		if err := s.queueDeletionEmail(ctx, tx, orgID); err != nil {
			return err
		}
		return q.DeleteOrganization(ctx, sqlc.DeleteOrganizationParams{ID: orgID})
	})
}

func (s *Service) requireRole(
	ctx context.Context,
	userID, orgID uuid.UUID,
	roles ...string,
) (sqlc.OrganizationMember, error) {
	if userID == uuid.Nil {
		return sqlc.OrganizationMember{}, apperror.NewUnauthorized("authentication required")
	}
	if err := validateOrganizationID(orgID); err != nil {
		return sqlc.OrganizationMember{}, err
	}

	member, err := s.repo.GetMember(ctx, sqlc.GetOrganizationMemberParams{OrganizationID: orgID, UserID: userID})
	if err != nil {
		return sqlc.OrganizationMember{}, apperror.NewNotFound("organization not found")
	}
	for _, role := range roles {
		if member.Role == role {
			return member, nil
		}
	}
	return sqlc.OrganizationMember{}, apperror.NewForbidden("organization role does not permit this action")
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
			Status:    org.Status,
			Role:      org.MemberRole,
			CreatedAt: pgconv.TimestamptzToTime(org.CreatedAt),
			UpdatedAt: pgconv.TimestamptzToTime(org.UpdatedAt),
		})
	}

	return responses, nil
}

func (s *Service) requireMember(ctx context.Context, userID, orgID uuid.UUID) error {
	if userID == uuid.Nil {
		return apperror.NewUnauthorized("authentication required")
	}
	if err := validateOrganizationID(orgID); err != nil {
		return err
	}

	if _, err := s.repo.GetMember(
		ctx,
		sqlc.GetOrganizationMemberParams{OrganizationID: orgID, UserID: userID},
	); err != nil {
		return apperror.NewNotFound("organization not found")
	}

	return nil
}

func toResponse(org sqlc.Organization, role string) Response {
	return Response{
		ID:        org.ID,
		Name:      org.Name,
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
