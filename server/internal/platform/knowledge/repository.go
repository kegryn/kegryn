package knowledge

import (
	"context"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

type Repository struct {
	queries *sqlc.Queries
}

func NewRepository(queries *sqlc.Queries) *Repository {
	return &Repository{queries: queries}
}

func (r *Repository) create(ctx context.Context, org uuid.UUID, name string) (KnowledgeCollection, error) {
	row, err := r.queries.CreateKnowledgeCollection(ctx, sqlc.CreateKnowledgeCollectionParams{
		OrganizationID: org, Name: name,
	})
	return collection(row), err
}

func (r *Repository) get(ctx context.Context, org, id uuid.UUID) (KnowledgeCollection, error) {
	row, err := r.queries.GetKnowledgeCollection(ctx, sqlc.GetKnowledgeCollectionParams{
		OrganizationID: org, ID: id,
	})
	return collection(row), err
}

func (r *Repository) attach(ctx context.Context, org, agent, knowledge uuid.UUID) error {
	_, err := r.queries.AttachAgentKnowledge(ctx, sqlc.AttachAgentKnowledgeParams{
		OrganizationID: org, AgentID: agent, KnowledgeID: knowledge,
	})
	return err
}

func (r *Repository) detach(ctx context.Context, org, agent, knowledge uuid.UUID) error {
	return r.queries.DetachAgentKnowledge(ctx, sqlc.DetachAgentKnowledgeParams{
		OrganizationID: org, AgentID: agent, KnowledgeID: knowledge,
	})
}

func (r *Repository) createPDF(ctx context.Context, upload pdfUpload) error {
	_, err := r.queries.CreateKnowledgePDF(ctx, sqlc.CreateKnowledgePDFParams{
		SourceID: upload.sourceID, RevisionID: upload.revisionID,
		OrganizationID: upload.organizationID, KnowledgeID: upload.knowledgeID,
		StorageID: upload.storageID, Name: upload.name, ObjectKey: upload.objectKey,
	})
	return err
}

func (r *Repository) finishUpload(
	ctx context.Context,
	upload pdfUpload,
	status string,
) (SourceRevision, error) {
	row, err := r.queries.FinishKnowledgeUpload(ctx, sqlc.FinishKnowledgeUploadParams{
		ID: upload.revisionID, OrganizationID: upload.organizationID, Status: status,
	})
	return SourceRevision{
		SourceID:   row.SourceID,
		RevisionID: row.ID,
		Name:       upload.name,
		Status:     row.Status,
		CreatedAt:  row.CreatedAt.Time,
	}, err
}

func (r *Repository) getSource(
	ctx context.Context,
	org, knowledge, source uuid.UUID,
) (SourceRevision, error) {
	row, err := r.queries.GetKnowledgeSourceRevision(ctx, sqlc.GetKnowledgeSourceRevisionParams{
		OrganizationID: org, KnowledgeID: knowledge, SourceID: source,
	})
	return SourceRevision{
		SourceID:   row.SourceID,
		RevisionID: row.RevisionID,
		Name:       row.Name,
		Status:     row.Status,
		CreatedAt:  row.CreatedAt.Time,
	}, err
}

func collection(row sqlc.KnowledgeCollection) KnowledgeCollection {
	return KnowledgeCollection{
		ID: row.ID, OrganizationID: row.OrganizationID,
		Name: row.Name, CreatedAt: row.CreatedAt.Time,
	}
}
