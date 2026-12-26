package knowledge

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/kegryn/kegryn/server/internal/integrations/embeddings"
	"github.com/kegryn/kegryn/server/internal/integrations/qdrant"
	"github.com/kegryn/kegryn/server/internal/platform/storage"
	"github.com/kegryn/kegryn/server/pkg/apperror"
	"github.com/kegryn/kegryn/server/pkg/listquery"
)

type Service struct {
	repo    *Repository
	storage *storage.Service
}

func NewService(repo *Repository, storage *storage.Service) *Service {
	return &Service{repo: repo, storage: storage}
}

func (s *Service) Create(
	ctx context.Context,
	org uuid.UUID,
	input CreateKnowledgeRequest,
) (KnowledgeCollection, error) {
	name, err := normalizeName(input.Name, 128)
	if err != nil {
		return KnowledgeCollection{}, err
	}
	result, err := s.repo.create(ctx, org, name)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return KnowledgeCollection{}, apperror.NewConflict(
			"a knowledge collection with this name already exists",
		)
	}
	if err != nil {
		return KnowledgeCollection{}, apperror.NewInternal("create knowledge collection", err)
	}
	return result, nil
}

func (s *Service) Get(ctx context.Context, org, id uuid.UUID) (KnowledgeCollection, error) {
	result, err := s.repo.get(ctx, org, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return KnowledgeCollection{}, apperror.NewNotFound("knowledge collection not found")
	}
	if err != nil {
		return KnowledgeCollection{}, apperror.NewInternal("get knowledge collection", err)
	}
	return result, nil
}

func (s *Service) Attach(ctx context.Context, org, agent, knowledge uuid.UUID) error {
	err := s.repo.attach(ctx, org, agent, knowledge)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.NewNotFound("agent or knowledge collection not found")
	}
	if err != nil {
		return apperror.NewInternal("attach knowledge", err)
	}
	return nil
}

func (s *Service) Detach(ctx context.Context, org, agent, knowledge uuid.UUID) error {
	if err := s.repo.detach(ctx, org, agent, knowledge); err != nil {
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
	name, err := normalizeName(name, 255)
	if err != nil {
		return SourceRevision{}, err
	}
	if err := validatePDF(data); err != nil {
		return SourceRevision{}, err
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
	upload := pdfUpload{
		sourceID: source, revisionID: revision, organizationID: org, knowledgeID: knowledge,
		storageID: storageID, name: name, objectKey: key,
	}
	// Anchor the write deadline before creating the pending revision.
	uploadCtx, stopUpload := context.WithTimeout(ctx, 2*time.Minute)
	defer stopUpload()
	err = s.repo.createPDF(uploadCtx, upload)
	if errors.Is(err, pgx.ErrNoRows) {
		return SourceRevision{}, apperror.NewConflict("knowledge collection or storage destination changed")
	}
	if err != nil {
		return SourceRevision{}, apperror.NewInternal("prepare knowledge upload", err)
	}
	uploadErr := client.PutObject(uploadCtx, key, "application/pdf", bytes.NewReader(data), int64(len(data)))
	status := "uploaded"
	if uploadErr != nil {
		status = "failed"
	}
	updateCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	result, err := s.repo.finishUpload(updateCtx, upload, status)
	if err != nil {
		return SourceRevision{}, apperror.NewInternal("record knowledge upload outcome", err)
	}
	if uploadErr != nil {
		return SourceRevision{}, apperror.NewServiceUnavailable("could not upload PDF to storage", uploadErr)
	}
	return result, nil
}

func (s *Service) GetSource(ctx context.Context, org, knowledge, source uuid.UUID) (SourceRevision, error) {
	result, err := s.repo.getSource(ctx, org, knowledge, source)
	if errors.Is(err, pgx.ErrNoRows) {
		return SourceRevision{}, apperror.NewNotFound("knowledge source not found")
	}
	if err != nil {
		return SourceRevision{}, apperror.NewInternal("get knowledge source", err)
	}
	return result, nil
}

func (s *Service) DeleteSource(ctx context.Context, org, knowledge, source uuid.UUID) error {
	if err := s.repo.deleteSource(ctx, org, knowledge, source); err != nil {
		return apperror.NewInternal("delete knowledge source", err)
	}
	return nil
}

var (
	ErrSessionInactive = errors.New("knowledge search session is inactive")
	ErrInvalidQuery    = errors.New("knowledge search query must contain 1 to 1000 characters")
)

type Index struct {
	vectors    *qdrant.Client
	embeddings *embeddings.Client
}

// OpenIndex enables Knowledge when a local embedding endpoint is configured.
func OpenIndex(qdrantAddress, embeddingAddress string) (*Index, error) {
	if embeddingAddress == "" {
		return nil, nil
	}
	client, err := embeddings.New(embeddingAddress)
	if err != nil {
		return nil, err
	}
	vectors, err := openVectors(qdrantAddress)
	if err != nil {
		return nil, err
	}
	return &Index{vectors: vectors, embeddings: client}, nil
}

func openVectors(address string) (*qdrant.Client, error) {
	return qdrant.New(qdrant.Config{
		Address: address, Collection: "knowledge_nomic_v1_5_q_fe0100_" + embeddings.Revision[:12],
		Dimensions: embeddings.Dimensions,
	})
}

func (i *Index) Close() error {
	return i.vectors.Close()
}

func (i *Index) Search(
	ctx context.Context,
	repo *Repository,
	session LiveSession,
	query string,
) ([]qdrant.Result, error) {
	query = strings.TrimSpace(query)
	if query == "" || utf8.RuneCountInString(query) > 1000 || strings.ContainsRune(query, 0) {
		return nil, ErrInvalidQuery
	}
	org, revisions, err := repo.liveRevisions(ctx, session)
	if err != nil || len(revisions) == 0 {
		return nil, err
	}
	embedded, err := i.embeddings.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	results, err := i.vectors.Search(ctx, org, revisions, embedded, 3)
	if err != nil || len(results) == 0 {
		return results, err
	}

	// Recheck after external calls so a detached collection or replaced revision stays hidden.
	_, current, err := repo.liveRevisions(ctx, session)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(results, func(result qdrant.Result) bool {
		return !slices.Contains(current, result.RevisionID)
	}), nil
}

func (s *Service) ListCollections(
	ctx context.Context,
	org uuid.UUID,
	page listquery.Page,
) ([]KnowledgeCollection, error) {
	items, err := s.repo.listCollections(ctx, org, page)
	if err != nil {
		return nil, apperror.NewInternal("list knowledge collections", err)
	}
	return items, nil
}

func (s *Service) ListSources(
	ctx context.Context,
	org, id uuid.UUID,
	page listquery.Page,
) ([]SourceRevision, error) {
	if _, err := s.Get(ctx, org, id); err != nil {
		return nil, err
	}
	items, err := s.repo.listSources(ctx, org, id, page)
	if err != nil {
		return nil, apperror.NewInternal("list knowledge sources", err)
	}
	return items, nil
}

func (s *Service) ListAgents(
	ctx context.Context,
	org, id uuid.UUID,
	page listquery.Page,
) ([]AgentAttachment, error) {
	if _, err := s.Get(ctx, org, id); err != nil {
		return nil, err
	}
	items, err := s.repo.listAgents(ctx, org, id, page)
	if err != nil {
		return nil, apperror.NewInternal("list knowledge agents", err)
	}
	return items, nil
}
