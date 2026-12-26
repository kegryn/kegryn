package knowledge

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/platform/storage"
	"github.com/kegryn/kegryn/server/pkg/apperror"
)

type Service struct {
	queries *sqlc.Queries
	storage *storage.Service
}

func NewService(queries *sqlc.Queries, storage *storage.Service) *Service {
	return &Service{queries: queries, storage: storage}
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

func (s *Service) Attach(ctx context.Context, org, agent, knowledge uuid.UUID) error {
	_, err := s.queries.AttachAgentKnowledge(ctx, sqlc.AttachAgentKnowledgeParams{
		OrganizationID: org, AgentID: agent, KnowledgeID: knowledge,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.NewNotFound("agent or knowledge collection not found")
	}
	if err != nil {
		return apperror.NewInternal("attach knowledge", err)
	}
	return nil
}

func (s *Service) Detach(ctx context.Context, org, agent, knowledge uuid.UUID) error {
	if err := s.queries.DetachAgentKnowledge(ctx, sqlc.DetachAgentKnowledgeParams{
		OrganizationID: org, AgentID: agent, KnowledgeID: knowledge,
	}); err != nil {
		return apperror.NewInternal("detach knowledge", err)
	}
	return nil
}

func (s *Service) UploadPDF(
	ctx context.Context,
	org, knowledge uuid.UUID,
	name string,
	data []byte,
) (SourceRevision, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 255 || strings.ContainsRune(name, 0) {
		return SourceRevision{}, apperror.NewBadRequest("name must contain 1 to 255 characters")
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		return SourceRevision{}, apperror.NewBadRequest("body must be a PDF document")
	}
	if _, err := s.Get(ctx, org, knowledge); err != nil {
		return SourceRevision{}, err
	}
	storageID, client, err := s.storage.ForKnowledgeUpload(ctx, org)
	if err != nil {
		return SourceRevision{}, err
	}
	source, revision := uuid.New(), uuid.New()
	key := "kegryn/knowledge/" + knowledge.String() + "/" + source.String() + "/" + revision.String() + "/original.pdf"
	_, err = s.queries.CreateKnowledgePDF(ctx, sqlc.CreateKnowledgePDFParams{
		SourceID: source, RevisionID: revision, OrganizationID: org, KnowledgeID: knowledge,
		StorageID: storageID, Name: name, ObjectKey: key,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return SourceRevision{}, apperror.NewConflict("knowledge collection or storage destination changed")
	}
	if err != nil {
		return SourceRevision{}, apperror.NewInternal("prepare knowledge upload", err)
	}
	uploadErr := client.PutObject(ctx, key, "application/pdf", bytes.NewReader(data), int64(len(data)))
	status := "uploaded"
	if uploadErr != nil {
		status = "failed"
	}
	updateCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	row, err := s.queries.FinishKnowledgeUpload(updateCtx, sqlc.FinishKnowledgeUploadParams{
		ID: revision, OrganizationID: org, Status: status,
	})
	if err != nil {
		return SourceRevision{}, apperror.NewInternal("record knowledge upload outcome", err)
	}
	if uploadErr != nil {
		return SourceRevision{}, apperror.NewServiceUnavailable("could not upload PDF to storage", uploadErr)
	}
	return SourceRevision{
		SourceID:   source,
		RevisionID: revision,
		Name:       name,
		Status:     row.Status,
		CreatedAt:  row.CreatedAt.Time,
	}, nil
}

func (s *Service) GetSource(ctx context.Context, org, knowledge, source uuid.UUID) (SourceRevision, error) {
	row, err := s.queries.GetKnowledgeSourceRevision(ctx, sqlc.GetKnowledgeSourceRevisionParams{
		OrganizationID: org, KnowledgeID: knowledge, SourceID: source,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return SourceRevision{}, apperror.NewNotFound("knowledge source not found")
	}
	if err != nil {
		return SourceRevision{}, apperror.NewInternal("get knowledge source", err)
	}
	return SourceRevision{
		SourceID:   row.SourceID,
		RevisionID: row.RevisionID,
		Name:       row.Name,
		Status:     row.Status,
		CreatedAt:  row.CreatedAt.Time,
	}, nil
}
