package knowledge

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/pkg/apperror"
)

type Service struct {
	queries *sqlc.Queries
}

func NewService(queries *sqlc.Queries) *Service {
	return &Service{queries: queries}
}

func (s *Service) Create(
	ctx context.Context,
	org uuid.UUID,
	input CreateKnowledgeRequest,
) (KnowledgeCollection, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" || utf8.RuneCountInString(name) > 128 || strings.ContainsRune(name, 0) {
		return KnowledgeCollection{}, apperror.NewBadRequest("name must contain 1 to 128 characters")
	}
	row, err := s.queries.CreateKnowledgeCollection(ctx, sqlc.CreateKnowledgeCollectionParams{
		OrganizationID: org, Name: name,
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return KnowledgeCollection{}, apperror.NewConflict(
			"a knowledge collection with this name already exists",
		)
	}
	if err != nil {
		return KnowledgeCollection{}, apperror.NewInternal("create knowledge collection", err)
	}
	return collection(row), nil
}

func (s *Service) Get(ctx context.Context, org, id uuid.UUID) (KnowledgeCollection, error) {
	row, err := s.queries.GetKnowledgeCollection(ctx, sqlc.GetKnowledgeCollectionParams{
		OrganizationID: org, ID: id,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return KnowledgeCollection{}, apperror.NewNotFound("knowledge collection not found")
	}
	if err != nil {
		return KnowledgeCollection{}, apperror.NewInternal("get knowledge collection", err)
	}
	return collection(row), nil
}
