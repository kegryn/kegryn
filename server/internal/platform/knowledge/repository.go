package knowledge

import (
	"context"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/integrations/embeddings"
	"github.com/kegryn/kegryn/server/pkg/listquery"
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

func (r *Repository) claimIndex(
	ctx context.Context,
	revision, attempt uuid.UUID,
) (sqlc.ClaimKnowledgeIndexRow, error) {
	return r.queries.ClaimKnowledgeIndex(
		ctx,
		sqlc.ClaimKnowledgeIndexParams{RevisionID: revision, AttemptID: attempt},
	)
}

func (r *Repository) indexStatus(ctx context.Context, revision uuid.UUID) (string, error) {
	return r.queries.GetKnowledgeIndexStatus(ctx, sqlc.GetKnowledgeIndexStatusParams{RevisionID: revision})
}

func (r *Repository) finishIndex(ctx context.Context, revision, attempt uuid.UUID, status string) error {
	_, err := r.queries.FinishKnowledgeIndex(ctx, sqlc.FinishKnowledgeIndexParams{
		RevisionID: revision, AttemptID: attempt, Status: status,
		EmbeddingModel: embeddings.Model, EmbeddingRevision: embeddings.Revision,
		EmbeddingDimensions: embeddings.Dimensions,
	})
	return err
}

func (r *Repository) liveRevisions(ctx context.Context, session LiveSession) (uuid.UUID, []uuid.UUID, error) {
	rows, err := r.queries.LiveKnowledgeRevisions(ctx, sqlc.LiveKnowledgeRevisionsParams{
		SessionID: session.ID, InstanceID: session.InstanceID, SessionGeneration: session.Generation,
		EmbeddingModel: embeddings.Model, EmbeddingRevision: embeddings.Revision,
		EmbeddingDimensions: embeddings.Dimensions,
	})
	if err != nil {
		return uuid.Nil, nil, err
	}
	if len(rows) == 0 {
		return uuid.Nil, nil, ErrSessionInactive
	}
	revisions := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		if row.ActiveRevisionID != nil {
			revisions = append(revisions, *row.ActiveRevisionID)
		}
	}
	return rows[0].OrganizationID, revisions, nil
}

func (r *Repository) deleteSource(ctx context.Context, org, knowledge, source uuid.UUID) error {
	return r.queries.DeleteKnowledgeSource(ctx, sqlc.DeleteKnowledgeSourceParams{
		OrganizationID: org, KnowledgeID: knowledge, SourceID: source,
	})
}

func (r *Repository) claimCleanup(ctx context.Context) (sqlc.ClaimKnowledgeCleanupRow, error) {
	return r.queries.ClaimKnowledgeCleanup(ctx)
}

func (r *Repository) cleanupRevisions(
	ctx context.Context, source sqlc.ClaimKnowledgeCleanupRow,
) ([]sqlc.ListKnowledgeCleanupRevisionsRow, error) {
	return r.queries.ListKnowledgeCleanupRevisions(ctx, sqlc.ListKnowledgeCleanupRevisionsParams{
		SourceID: source.ID, OrganizationID: source.OrganizationID,
	})
}

func (r *Repository) finishCleanupRevision(
	ctx context.Context, source sqlc.ClaimKnowledgeCleanupRow, revision uuid.UUID,
) error {
	return r.queries.FinishKnowledgeCleanupRevision(ctx, sqlc.FinishKnowledgeCleanupRevisionParams{
		SourceID: source.ID, OrganizationID: source.OrganizationID, RevisionID: revision,
	})
}

func (r *Repository) finishCleanup(ctx context.Context, source sqlc.ClaimKnowledgeCleanupRow) error {
	return r.queries.FinishKnowledgeCleanup(ctx, sqlc.FinishKnowledgeCleanupParams{
		SourceID: source.ID, OrganizationID: source.OrganizationID,
	})
}

func (r *Repository) abandonStaleUploads(ctx context.Context) error {
	_, err := r.queries.AbandonStaleKnowledgeUploads(ctx)
	return err
}

func (r *Repository) listCollections(
	ctx context.Context, org uuid.UUID, page listquery.Page,
) ([]KnowledgeCollection, error) {
	rows, err := r.queries.ListKnowledgeCollections(ctx, sqlc.ListKnowledgeCollectionsParams{
		OrganizationID: org, FetchLimit: page.Limit + 1, PageOffset: page.Offset,
	})
	if err != nil {
		return nil, err
	}
	items := make([]KnowledgeCollection, 0, len(rows))
	for _, row := range rows {
		items = append(items, collection(row))
	}
	return items, nil
}

func (r *Repository) listSources(
	ctx context.Context, org, id uuid.UUID, page listquery.Page,
) ([]SourceRevision, error) {
	rows, err := r.queries.ListKnowledgeSources(ctx, sqlc.ListKnowledgeSourcesParams{
		OrganizationID: org, KnowledgeID: id, FetchLimit: page.Limit + 1, PageOffset: page.Offset,
	})
	if err != nil {
		return nil, err
	}
	items := make([]SourceRevision, 0, len(rows))
	for _, row := range rows {
		items = append(items, SourceRevision{
			SourceID: row.SourceID, RevisionID: row.RevisionID, Name: row.Name,
			Status: row.Status, CreatedAt: row.CreatedAt.Time,
		})
	}
	return items, nil
}

func (r *Repository) listAgents(
	ctx context.Context, org, id uuid.UUID, page listquery.Page,
) ([]AgentAttachment, error) {
	rows, err := r.queries.ListKnowledgeAgents(ctx, sqlc.ListKnowledgeAgentsParams{
		OrganizationID: org, KnowledgeID: id, FetchLimit: page.Limit + 1, PageOffset: page.Offset,
	})
	if err != nil {
		return nil, err
	}
	items := make([]AgentAttachment, 0, len(rows))
	for _, row := range rows {
		items = append(items, AgentAttachment(row))
	}
	return items, nil
}
